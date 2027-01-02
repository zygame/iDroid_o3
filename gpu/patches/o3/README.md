# O3 GPU patch archive

This directory keeps the original pre-port fork GPU patches carried over from `095ec3d` as a
reference archive. The core XRing O3 and iPhone Duo patches have been rebased onto the upstream
`v0.15.2` sources (`metal2vulkan@9d1c797cecca18753654ff53e7e088c65bd083f1`,
`reims-vgpu@54088c083375e137b27a1cc341d1333e0948c391`) and promoted to the active series.

## Active rebased patches (in default `series`)

### `gpu/patches/metal2vulkan/` (6 patches, series total 134)

1. `Runtime-support-disjoint-image-and-buffer-memory-typ.patch` — size heap textures and route
   disjoint non-lazy device-local images into image-only `VkDeviceMemory` blocks while preserving
   `Sides` and `HostBytes` accounting.
2. `Runtime-pool-disjoint-image-slabs-with-tiered-reserv.patch` — consolidate tiered image-only
   slab pooling (`Small` 2 MiB cap 1, `Medium` 8 MiB cap 1, `Large` 64 MiB cap 2, `Huge` 128 MiB
   cap 2, `Oversize` > 128 MiB cap 0), heap-scaled pressure bounds (loose `heap/64` clamped
   `128..=256 MiB`, held `heap/8` clamped `1536..=2048 MiB`, 500 ms grace), FIFO/LRU loose eviction
   under pressure, quiet-pass 1-reserve parity, and `Sides`-checked loose reuse (without
   `diag1498` instrumentation).
3. `Runtime-gate-XRing-O3-r56p0-optimal-color-AFBC-worka.patch` — keep default optimal color AFBC
   compression on XRing O3 `r56p0` unless `O3_NO_COLOR_AFBC` is set; bumps `RUNTIME_VERSION`.
4. `Runtime-accept-VK_ARM_rasterization_order_attachment.patch` — fall back to
   `VK_ARM_rasterization_order_attachment_access` when the EXT name is absent.
5. `Runtime-keep-cross-pass-shadow_clean-across-over-buf.patch` — stop clearing cross-pass
   `shadow_clean` on over-buffer copies into `TextureBacking::Buffer` images.
6. `Runtime-defer-alternate-pass-compilation-and-expand-.patch` — defer alternate pass compilation
   (keeping mesh and indirect eager) and double resident hot cache entry limits on `Mali-G2-Ultra-NX`
   with the ARM proprietary driver when `O3_FAST` is set.

### `gpu/patches/reims-vgpu/` (1 patch, series total 75)

1. `android-size-the-direct-AHB-ring-from-the-active-nat.patch` — query `self.native.pixels()` in
   `android_ahb_sink()` so Duo fold window replacements size the direct AHB ring from the active
   native window.

## Superseded by upstream `v0.15.2`

Upstream `v0.15.2` already covers these areas in the active series, so the corresponding archived
patches were not re-applied:

- **Shared-pool dma-heap import & export**: `Runtime-import-Android-dma-heap-for-Shared-pool.patch`,
  `Runtime-export-Android-Shared-pool-blocks-as-mappabl.patch`,
  `pool-support-mapping-Shared-pool-pieces-via-exported.patch`,
  `Declare-escaped-non-coherent-Shared-pool-blocks-to-r.patch`
- **Memoryless transient scratch & `ShaderRead` usage**:
  `Runtime-give-memoryless-scratch-with-ShaderRead-usag.patch`,
  `Runtime-allow-transient-Memoryless-colour-attachment.patch`,
  `Runtime-prune-unused-trailing-Memoryless-color-attac.patch`,
  `Omit-final-stores-of-cleared-memoryless-colour-scrat.patch`,
  `Runtime-omit-final-stores-of-memoryless-multisample-.patch`,
  `Runtime-omit-memoryless-stores-on-dynamic-rendering-.patch`,
  `Discard-mixed-memoryless-MSAA-sources-when-copying-o.patch`
- **Mali r49p1 AFBC / Shared-heap scoping & Private pool sizing**:
  `Runtime-scope-Mali-r49p1-AFBC-and-Shared-heap-workar.patch`,
  `Runtime-raise-Private-pool-unit-to-32-MiB-and-widen-.patch`,
  `Place-Shared-heap-images-separately-when-the-image-e.patch`
- **Android window replacement & heap queries**:
  `Android-the-display-s-window-can-be-replaced-while-i.patch`,
  `reims-vgpu-c-answer-HEAP_TEXTURE_SIZE_AND_ALIGN-dire.patch`
- **Vertex/fragment overlap, `surface_cache`, and AIR program-scope bindings**:
  vertex/fragment overlap 3-patch chain (`A-pass-moves-the-placed-textures-*`,
  `A-pass-s-vertex-work-runs-beside-*`, `A-placed-texture-s-write-leaves-*`),
  `surface_cache-keep-shapes-clean-*` (upstream `shapes_in_buffer` in `cmdbuf.rs`),
  `AIR-bind-program-scope-*` (upstream `global_binding.rs`)

## Stage-3 archive (kept here, not in default `series`)

The remaining heavy, experimental, or diagnostic patches stay archived in this directory for future
real-device evaluation:

- Whole-out coalescing / deferral patches (`decode-coalesce-*`, `decode-defer-*`)
- Direct-region dma-buf backing & probe (`os-graphics-c-support-direct-dma-buf-*`,
  `os-graphics-c-vulkan-probe-dma-buf-*`, `rt_platform-warn-once-*`)
- `diag1498` diagnostics (`Runtime-diag1498-*`, `diag1498-*`)
- Older/superseded reference patches (SYNC_FD eventfd wait chain,
  `Runtime-adapt-steelbrain-*`, `Runtime-accept-verified-physical-page-*`,
  `Runtime-compare-the-32-MiB-*`, `Runtime-disable-tile-image-reads-*`,
  `Runtime-keep-hot-cache-filesystem-*`, `Runtime-no-lookup-waits-*`,
  `Runtime-query-external-buffer-*`, `A-Mac-without-Xcode-*`,
  `Android-give-the-Vulkan-platform-a-pipeline-answers-*`)
