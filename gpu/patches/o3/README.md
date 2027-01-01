# O3 GPU patch archive (not in the default series)

These patch files are the fork-only metal2vulkan and reims-vgpu patches carried over
from `origin/main`. Upstream v0.15.2 moved `gpu/sources.lock` forward (metal2vulkan
`9d1c...`, reims-vgpu `54088...`) and rewrote its own patch series, so these files do
not apply to the current sources unchanged. They are kept here as the reference patch
set for a follow-up rebase and real-device evaluation. Rebase them one by one onto the
v0.15.2 sources before adding them back to the active `series` files.
