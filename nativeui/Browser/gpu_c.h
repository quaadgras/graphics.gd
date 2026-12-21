// The GPU route for pages on Wayland (gpu_gtk.c): Vulkan copies the frames
// that the Browser's compositor (wl_*.go) takes as dmabufs into images
// that Godot's RenderingDevice shares. Only on Godot's thread.

#include <stdint.h>

// bv_gpu_init readies the route on Godot's Vulkan instance, physical
// device and device: 0, with the GPU's render node (a dev_t) and the
// dmabuf formats and modifiers it can copy (a memfd of linux-dmabuf's
// format table, and its size), or -1 with the reason in err.
int bv_gpu_init(char *err, int errlen, uint64_t instance, uint64_t physical, uint64_t device, uint64_t *render_device, int *formats, uint32_t *formats_size);
// BV_GPU_LAYERS layers (surfaces drawn) may be on the GPU at once.
#define BV_GPU_LAYERS 64
// BV_GPU_RING images take a layer's frames in turn.
#define BV_GPU_RING 4
// bv_gpu_copy starts copying a frame of layer v's (a single-plane BGRA
// dmabuf, of a serial that's the buffer's alone) into its next image, on
// the GPU, once the client has drawn it: 4 if it has started, which
// bv_gpu_done tells the end of; 8 if it can't start yet (the layer is
// still copying, or the client drawing), to be asked again; with 2 if the
// layer's images are new (of the frame's size), for bv_gpu_image to
// report; else 0, if it failed.
int bv_gpu_copy(int v, int fd, uint32_t offset, uint32_t stride, uint64_t modifier, int w, int h, uint64_t serial);
// bv_gpu_done reports the end of layer v's copy: 1 with the image it's
// in, once done; 0 if still copying; -1 if it failed, or none started.
int bv_gpu_done(int v, int *slot);
// bv_gpu_image is image i of layer v, a VkImage of Godot's device.
uint64_t bv_gpu_image(int v, int i);
// bv_gpu_tick lets go of images that Godot no longer draws: once a frame.
void bv_gpu_tick(void);
// bv_gpu_close lets layer v's images go.
void bv_gpu_close(int v);
