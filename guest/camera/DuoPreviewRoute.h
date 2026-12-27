// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

// Included by DuoPreview.c and the in-memory graph tests. The observed V68
// single-camera graph has one enabled route through these five nodes. Do not
// walk arbitrary camera outputs or guess which of two active branches is live.
static inline Obj duoPreviewEnd(Obj first, Obj *firstOutput) {
  const char *path[] = {"BWPixelTransferNode", "BWFanOutNode", "BWStreamingFilterNode",
                        "BWAssistiveOverlayNode", "BWFanOutNode", "BWImageQueueSinkNode"};
  Obj node = first;
  for (int step = 0; step < 6; ++step) {
    Obj outputs = prop(node, "outputs");
    long n = number(outputs, "count");
    if (n <= 0 || n > 6) return 0;
    Obj chosen = 0, next = 0;
    for (long j = 0; j < n; ++j) {
      Obj out = at(outputs, j);
      if (flag(out, "mediaTypeIsVideo") == 0) continue;
      Obj connection = prop(out, "connection");
      Obj input = prop(connection, "input");
      int enabled = flag(input, "isEnabled"), suspended = flag(connection, "suspended");
      int discards = flag(out, "discardsSampleData");
      if (enabled == 0 || suspended == 1 || discards == 1) continue;
      if (chosen || enabled != 1 || suspended != 0 || discards != 0 ||
          flag(out, "mediaTypeIsVideo") != 1 || flag(out, "mediaTypeIsSecureVideo") != 0 ||
          flag(input, "mediaTypeIsSecureVideo") != 0 || !has(out, "emitSampleBuffer:")) return 0;
      next = prop(input, "node");
      if (!next || !namedNode(next, path[step])) return 0;
      chosen = out;
    }
    if (!chosen) return 0;
    if (step == 0) *firstOutput = chosen;
    if (step == 5) return chosen;
    node = next;
  }
  return 0;
}

// Lifetime is the stitcher's output, not the capture daemon. Input and sink
// are identity tokens only, never retained or dereferenced between frames.
typedef struct {
  Obj input, end;
  double last;
  unsigned attempts;
  int emitted;
} DuoPreviewState;

static inline void duoResetPreview(DuoPreviewState *s) {
  s->input = s->end = 0;
  s->attempts = 0;
  s->emitted = 0;
}

// Give the native graph three ordinary samples to start. Any native output
// disarms the fallback for the remaining session, even if it arrives late.
static inline int duoTryPreview(DuoPreviewState *s, Obj input, Obj end, double seconds) {
  if (!input || !end || !(seconds >= 0)) {
    duoResetPreview(s);
    return 0;
  }
  if (s->input == input && s->end == end && seconds == s->last) return 0;
  if (s->input != input || s->end != end || seconds < s->last || seconds - s->last > 0.75) {
    duoResetPreview(s);
    s->input = input;
    s->end = end;
  }
  s->last = seconds;
  if (s->emitted) return 0;
  if (s->attempts < 3) {
    ++s->attempts;
    return 0;
  }
  return 1;
}
