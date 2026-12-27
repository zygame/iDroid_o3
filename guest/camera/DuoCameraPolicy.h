// SPDX-License-Identifier: GPL-3.0-or-later
#pragma once

// Only known Camera.app main preview sizes, in points. The clock, window,
// sensor and capture outputs keep their own coordinate systems.
static inline int duoRearAngle(double width, double height) {
  if (!(width > 0 && width < 1200 && height > 0 && height < 1200)) return 0;
  int w = (int)(width + 0.5), h = (int)(height + 0.5);
  if (h >= 663 && h <= 674 && ((w >= 470 && w <= 480) || (w >= 944 && w <= 957))) return 180;
  if (w == 466 && h == 678) return 90;
  return 0;
}

// PortType comes from provider.m on the pixel buffer, sometimes also
// propagated into the sample. Never infer the lens from geometry alone.
static inline int duoFrontPorts(int pixelKnown, int pixelFront, int sampleKnown, int sampleFront) {
  return (pixelKnown || sampleKnown) && (!pixelKnown || pixelFront) && (!sampleKnown || sampleFront);
}
