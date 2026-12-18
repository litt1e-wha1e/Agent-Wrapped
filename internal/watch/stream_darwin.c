//go:build darwin && cgo

#include <CoreServices/CoreServices.h>
#include <dispatch/dispatch.h>
#include <stdlib.h>
#include "_cgo_export.h"

struct aw_stream {
    dispatch_queue_t queue;
    FSEventStreamRef stream;
};

static void events(ConstFSEventStreamRef stream, void *info, size_t count,
                   void *paths, const FSEventStreamEventFlags flags[],
                   const FSEventStreamEventId ids[]) {
    char **names = paths;
    for (size_t i = 0; i < count; ++i) {
        awMacWatchEvent((uintptr_t)info, names[i], flags[i]);
    }
}

static void barrier(void *unused) {}

// Called from the listener goroutine, never from the event callback.
// Drain the serial queue before Go retires the callback handle.
static void dispose(struct aw_stream *s) {
    FSEventStreamInvalidate(s->stream);
    dispatch_sync_f(s->queue, NULL, barrier);
    FSEventStreamRelease(s->stream);
    dispatch_release(s->queue);
    free(s);
}

void awStopWatch(struct aw_stream *s) {
    FSEventStreamStop(s->stream);
    dispose(s);
}

struct aw_stream *awStartWatch(const char *path, uintptr_t handle) {
    CFStringRef root = CFStringCreateWithFileSystemRepresentation(NULL, path);
    if (!root) return NULL;
    const void *items[] = {root};
    CFArrayRef paths = CFArrayCreate(NULL, items, 1, &kCFTypeArrayCallBacks);
    CFRelease(root);
    if (!paths) return NULL;

    struct aw_stream *s = calloc(1, sizeof(*s));
    if (!s) {
        CFRelease(paths);
        return NULL;
    }
    s->queue = dispatch_queue_create("agentwrapped.fsevents", DISPATCH_QUEUE_SERIAL);
    if (!s->queue) {
        CFRelease(paths);
        free(s);
        return NULL;
    }
    FSEventStreamContext context = {0, (void *)handle, NULL, NULL, NULL};
    s->stream = FSEventStreamCreate(NULL, events, &context, paths,
        kFSEventStreamEventIdSinceNow, 0.1,
        kFSEventStreamCreateFlagFileEvents | kFSEventStreamCreateFlagWatchRoot);
    CFRelease(paths);
    if (!s->stream) {
        dispatch_release(s->queue);
        free(s);
        return NULL;
    }
    FSEventStreamSetDispatchQueue(s->stream, s->queue);
    if (!FSEventStreamStart(s->stream)) {
        dispose(s);
        return NULL;
    }
    return s;
}
