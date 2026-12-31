#import <Cocoa/Cocoa.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#include "macos.h"
#include "_cgo_export.h"

static NSMutableDictionary<NSNumber *, void (^)(NSError *)> *gHandlers;
static long long gNextPromise;
static NSMutableSet *gLiveDelegates;
static NSMutableDictionary<NSNumber *, id> *gPromiseOwners; // promise id -> TDDragDelegate

@interface TDDragDelegate : NSObject <NSFilePromiseProviderDelegate, NSDraggingSource>
@property(nonatomic) unsigned long long token;
@property(nonatomic, strong) NSArray<NSString *> *names;
@property(nonatomic, strong) NSOperationQueue *queue;
@property(nonatomic) NSInteger outstanding; // promises not yet written (all of them until the drop)
@end

// NSFilePromiseProvider holds its delegate weakly, so gLiveDelegates keeps it alive until every promise
// has been written (or the drag was cancelled).
static void tdRelease(TDDragDelegate *del) {
    @synchronized(gLiveDelegates) {
        [gLiveDelegates removeObject:del];
    }
}

@implementation TDDragDelegate
- (NSString *)filePromiseProvider:(NSFilePromiseProvider *)provider fileNameForType:(NSString *)fileType {
    return self.names[[provider.userInfo intValue]];
}

- (void)filePromiseProvider:(NSFilePromiseProvider *)provider
          writePromiseToURL:(NSURL *)url
          completionHandler:(void (^)(NSError *))completionHandler {
    long long pid;
    @synchronized(gHandlers) {
        pid = ++gNextPromise;
        gHandlers[@(pid)] = [completionHandler copy];
        gPromiseOwners[@(pid)] = self;
    }
    goPromiseWrite(self.token, [provider.userInfo intValue], (char *)url.path.fileSystemRepresentation, pid);
}

- (NSOperationQueue *)operationQueueForFilePromiseProvider:(NSFilePromiseProvider *)provider {
    return self.queue;
}

- (NSDragOperation)draggingSession:(NSDraggingSession *)session
    sourceOperationMaskForDraggingContext:(NSDraggingContext)context {
    return context == NSDraggingContextOutsideApplication ? NSDragOperationCopy : NSDragOperationNone;
}

- (void)draggingSession:(NSDraggingSession *)session
           endedAtPoint:(NSPoint)screenPoint
              operation:(NSDragOperation)operation {
    if (operation == NSDragOperationNone) {
        tdRelease(self); // cancelled: no promise will be asked for
        return;
    }
    // Safety net in case the receiver never asks for some promises.
    __weak TDDragDelegate *weakSelf = self;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(6 * 3600 * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
        TDDragDelegate *strong = weakSelf;
        if (strong) {
            tdRelease(strong);
        }
    });
}
@end

bool tdStartDrag(void *nswindow, unsigned long long token, const char **names, const bool *isDir, int n) {
    if (nswindow == NULL || n <= 0) {
        return false;
    }
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        gHandlers = [NSMutableDictionary new];
        gLiveDelegates = [NSMutableSet new];
        gPromiseOwners = [NSMutableDictionary new];
    });
    NSWindow *win = (__bridge NSWindow *)nswindow;
    NSView *view = win.contentView;
    NSEvent *ev = [NSApp currentEvent];
    if (ev == nil || (ev.type != NSEventTypeLeftMouseDown && ev.type != NSEventTypeLeftMouseDragged)) {
        ev = [NSEvent mouseEventWithType:NSEventTypeLeftMouseDragged
                                location:win.mouseLocationOutsideOfEventStream
                           modifierFlags:0
                               timestamp:[[NSProcessInfo processInfo] systemUptime]
                            windowNumber:win.windowNumber
                                 context:nil
                             eventNumber:0
                              clickCount:1
                                pressure:1.0];
    }
    TDDragDelegate *del = [TDDragDelegate new];
    del.token = token;
    del.queue = [NSOperationQueue new];
    del.queue.qualityOfService = NSQualityOfServiceUserInitiated;
    NSMutableArray<NSString *> *nameList = [NSMutableArray arrayWithCapacity:n];
    NSMutableArray<NSDraggingItem *> *items = [NSMutableArray arrayWithCapacity:n];
    NSPoint p = [view convertPoint:ev.locationInWindow fromView:nil];
    for (int i = 0; i < n; i++) {
        NSString *name = [NSString stringWithUTF8String:names[i]];
        [nameList addObject:name];
        UTType *type = isDir[i] ? UTTypeFolder : ([UTType typeWithFilenameExtension:name.pathExtension] ?: UTTypeData);
        NSFilePromiseProvider *prov = [[NSFilePromiseProvider alloc] initWithFileType:type.identifier delegate:del];
        prov.userInfo = @(i);
        NSDraggingItem *item = [[NSDraggingItem alloc] initWithPasteboardWriter:prov];
        NSImage *icon = [[NSWorkspace sharedWorkspace] iconForContentType:type];
        icon.size = NSMakeSize(48, 48);
        CGFloat off = MIN(i, 4) * 6.0;
        [item setDraggingFrame:NSMakeRect(p.x - 24 + off, p.y - 24 - off, 48, 48) contents:icon];
        [items addObject:item];
    }
    del.names = nameList;
    del.outstanding = n;
    @synchronized(gLiveDelegates) {
        [gLiveDelegates addObject:del];
    }
    NSDraggingSession *session = [view beginDraggingSessionWithItems:items event:ev source:del];
    session.animatesToStartingPositionsOnCancelOrFail = YES;
    return session != nil;
}

void tdPromiseDone(long long promiseID, const char *err) {
    void (^handler)(NSError *) = nil;
    TDDragDelegate *owner = nil;
    @synchronized(gHandlers) {
        handler = gHandlers[@(promiseID)];
        owner = gPromiseOwners[@(promiseID)];
        [gHandlers removeObjectForKey:@(promiseID)];
        [gPromiseOwners removeObjectForKey:@(promiseID)];
        if (owner != nil && --owner.outstanding <= 0) {
            tdRelease(owner);
        }
    }
    if (handler == nil) {
        return;
    }
    NSError *e = nil;
    if (err != NULL) {
        e = [NSError errorWithDomain:@"io.github.j4pro.tridroid"
                                code:1
                            userInfo:@{NSLocalizedDescriptionKey : [NSString stringWithUTF8String:err]}];
    }
    handler(e);
}

char *tdPasteboardFiles(void) {
    @autoreleasepool {
        NSArray<NSURL *> *urls = [[NSPasteboard generalPasteboard]
            readObjectsForClasses:@[ NSURL.class ]
                          options:@{NSPasteboardURLReadingFileURLsOnlyKey : @YES}];
        if (urls.count == 0) {
            return NULL;
        }
        NSMutableArray<NSString *> *paths = [NSMutableArray arrayWithCapacity:urls.count];
        for (NSURL *u in urls) {
            [paths addObject:u.path];
        }
        return strdup([[paths componentsJoinedByString:@"\n"] UTF8String]);
    }
}
