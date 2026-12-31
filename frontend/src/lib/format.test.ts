import { formatBytes, formatSpeed, formatETA, formatDate, plural } from "./format";

test("formatBytes uses Finder-style base-1000 units", () => {
  expect(formatBytes(0)).toBe("0 B");
  expect(formatBytes(999)).toBe("999 B");
  expect(formatBytes(1536)).toBe("1.5 KB");
  expect(formatBytes(1_200_000_000)).toBe("1.2 GB");
  expect(formatBytes(5_368_709_120)).toBe("5.4 GB");
  expect(formatBytes(256e9)).toBe("256 GB");
  expect(formatBytes(-5)).toBe("0 B");
});

test("formatSpeed", () => {
  expect(formatSpeed(42_300_000)).toBe("42.3 MB/s");
  expect(formatSpeed(0)).toBe("—");
});

test("formatETA", () => {
  expect(formatETA(-1)).toBe("—");
  expect(formatETA(0)).toBe("0 s");
  expect(formatETA(12)).toBe("12 s");
  expect(formatETA(180)).toBe("3 min");
  expect(formatETA(3840)).toBe("1 h 4 min");
});

test("formatDate shows time for today and a date otherwise", () => {
  const now = new Date(2026, 11, 31, 20, 0);
  expect(formatDate(new Date(2026, 11, 31, 9, 5).toISOString(), now)).toMatch(/9:05|09:05/);
  expect(formatDate(new Date(2025, 0, 2).toISOString(), now)).toMatch(/2025/);
  expect(formatDate("0001-01-01T00:00:00Z", now)).toBe("—");
});

test("plural", () => {
  expect(plural(1, "file")).toBe("1 file");
  expect(plural(3, "file")).toBe("3 files");
});
