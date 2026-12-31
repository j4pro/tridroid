#include <stdbool.h>

// Starts a native drag of file promises from the window's content view. Must run on the main thread.
bool tdStartDrag(void *nswindow, unsigned long long token, const char **names, const bool *isDir, int n);
// Completes a promise created by goPromiseWrite. err is NULL on success.
void tdPromiseDone(long long promiseID, const char *err);
// Returns newline-separated file paths on the general pasteboard (malloc'd; caller frees) or NULL.
char *tdPasteboardFiles(void);
