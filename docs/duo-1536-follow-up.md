# Duo display follow-up for O3 1536

PR #16, build 1535-o3-22-g45b955a8, G and I captures. Compare the same gestures
at matching battery, temperature and observed refresh rates. Keep G as a control.
G ran 213 of 219 measured inner gesture intervals at 60 Hz. I ran the measured
gestures at 120 Hz. The outer paths are identical. Retest before choosing a default.

## P0

- [ ] Trace hinge, Android configuration, guest panel notification, guest mode
  request, resize and first inner present on one monotonic timeline. The first
  I unfold took 3399 ms to request the mode vs 148 ms on the next unfold.
  Resize took about 12 ms. Capture beyond 3 seconds and compare slow and fast
  unfolds after cold boot and while warm. Check for stale outer content.
- [ ] Trace the 120 Hz request across surface replacement and actual VSync.
  G retried three times. Check bounded recovery on both panels, including
  returning from background. Respect 60 Hz selection, thermal and power policy.

## P1

- [ ] Measure inner draw and queue waits separately during drag and the first
  240 ms of fling. Compare stale frames, present intervals above 22.5 ms and
  touch latency before and after queue changes. I presented 72.4 and 73.0 FPS.
- [ ] Split copy_wait_ms into guest render wait, AHB acquisition and blit.
  Check whether every fourth frame still spikes during 30 FPS web animation
  after the APT change. Correlate with actual present timestamps.
