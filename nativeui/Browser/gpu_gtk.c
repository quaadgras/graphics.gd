//go:build linux && !android && cgo

// The GPU route for pages on Wayland (see gpu_c.h): the Browser's
// compositor (wl_*.go) takes each frame as a dmabuf, which a Vulkan
// device of ours (Godot's lacks the extensions to import one) copies into
// an image whose memory Godot's device shares (VK_KHR_external_memory_fd,
// which Godot enables): Godot draws it as a texture, and no frame leaves
// the GPU.
//
// Vulkan is loaded at runtime, and no headers are needed to build: what's
// used of it is declared here. It's only called on Godot's thread.

#define _GNU_SOURCE
#include <dlfcn.h>
#include <poll.h>
#include <stddef.h>
#include <stdint.h>
#include <string.h>
#include <sys/mman.h>
#include <unistd.h>
#include "gpu_c.h"

// Vulkan's types: those used here, as vulkan_core.h has them.

typedef uint64_t VkHandle; // a non-dispatchable handle

enum {
	VK_STRUCTURE_TYPE_DEVICE_QUEUE_CREATE_INFO = 2,
	VK_STRUCTURE_TYPE_DEVICE_CREATE_INFO = 3,
	VK_STRUCTURE_TYPE_SUBMIT_INFO = 4,
	VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO = 5,
	VK_STRUCTURE_TYPE_FENCE_CREATE_INFO = 8,
	VK_STRUCTURE_TYPE_SEMAPHORE_CREATE_INFO = 9,
	VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO = 14,
	VK_STRUCTURE_TYPE_COMMAND_POOL_CREATE_INFO = 39,
	VK_STRUCTURE_TYPE_COMMAND_BUFFER_ALLOCATE_INFO = 40,
	VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO = 42,
	VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER = 45,
	VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_PROPERTIES_2 = 1000059001,
	VK_STRUCTURE_TYPE_FORMAT_PROPERTIES_2 = 1000059002,
	VK_STRUCTURE_TYPE_EXTERNAL_MEMORY_IMAGE_CREATE_INFO = 1000072001,
	VK_STRUCTURE_TYPE_EXPORT_MEMORY_ALLOCATE_INFO = 1000072002,
	VK_STRUCTURE_TYPE_IMPORT_MEMORY_FD_INFO_KHR = 1000074000,
	VK_STRUCTURE_TYPE_MEMORY_FD_PROPERTIES_KHR = 1000074001,
	VK_STRUCTURE_TYPE_MEMORY_GET_FD_INFO_KHR = 1000074002,
	VK_STRUCTURE_TYPE_IMPORT_SEMAPHORE_FD_INFO_KHR = 1000079000,
	VK_STRUCTURE_TYPE_MEMORY_DEDICATED_ALLOCATE_INFO = 1000127001,
	VK_STRUCTURE_TYPE_DRM_FORMAT_MODIFIER_PROPERTIES_LIST_EXT = 1000158000,
	VK_STRUCTURE_TYPE_IMAGE_DRM_FORMAT_MODIFIER_EXPLICIT_CREATE_INFO_EXT = 1000158004,
	VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_DRM_PROPERTIES_EXT = 1000353000,

	VK_FORMAT_B8G8R8A8_UNORM = 44,
	VK_IMAGE_TYPE_2D = 1,
	VK_IMAGE_CREATE_MUTABLE_FORMAT = 8,
	VK_SAMPLE_COUNT_1 = 1,
	VK_IMAGE_TILING_LINEAR = 1,
	VK_IMAGE_TILING_DRM_FORMAT_MODIFIER_EXT = 1000158000,
	VK_IMAGE_USAGE_TRANSFER_SRC = 1,
	VK_IMAGE_USAGE_TRANSFER_DST = 2,
	VK_IMAGE_USAGE_SAMPLED = 4,
	VK_IMAGE_LAYOUT_UNDEFINED = 0,
	VK_IMAGE_LAYOUT_GENERAL = 1,
	VK_IMAGE_LAYOUT_TRANSFER_SRC_OPTIMAL = 6,
	VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL = 7,
	VK_IMAGE_ASPECT_COLOR = 1,
	VK_QUEUE_GRAPHICS = 1,
	VK_QUEUE_COMPUTE = 2,
	VK_MEMORY_PROPERTY_DEVICE_LOCAL = 1,
	VK_EXTERNAL_MEMORY_HANDLE_TYPE_OPAQUE_FD = 1,
	VK_EXTERNAL_MEMORY_HANDLE_TYPE_DMA_BUF = 0x200,
	VK_FORMAT_FEATURE_TRANSFER_SRC = 0x4000,
	VK_FORMAT_FEATURE_SAMPLED_IMAGE = 1,
	VK_FORMAT_FEATURE_TRANSFER_DST = 0x8000,
	VK_COMMAND_POOL_CREATE_RESET_COMMAND_BUFFER = 2,
	VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT = 1,
	VK_ACCESS_MEMORY_READ = 0x8000,
	VK_ACCESS_MEMORY_WRITE = 0x10000,
	VK_PIPELINE_STAGE_TRANSFER = 0x1000,
	VK_PIPELINE_STAGE_ALL_COMMANDS = 0x10000,
	VK_SEMAPHORE_IMPORT_TEMPORARY = 1,
	VK_EXTERNAL_SEMAPHORE_HANDLE_TYPE_SYNC_FD = 0x10,
	VK_SUCCESS = 0,
	VK_NOT_READY = 1,
};
#define VK_QUEUE_FAMILY_IGNORED (~0u)
#define VK_QUEUE_FAMILY_FOREIGN_EXT (~2u)

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint32_t flags, queueFamilyIndex, queueCount;
	const float *pQueuePriorities;
} VkDeviceQueueCreateInfo;

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint32_t flags, queueCreateInfoCount;
	const VkDeviceQueueCreateInfo *pQueueCreateInfos;
	uint32_t enabledLayerCount;
	const char *const *ppEnabledLayerNames;
	uint32_t enabledExtensionCount;
	const char *const *ppEnabledExtensionNames;
	const void *pEnabledFeatures;
} VkDeviceCreateInfo;

typedef struct {
	uint32_t queueFlags, queueCount, timestampValidBits;
	uint32_t minImageTransferGranularity[3];
} VkQueueFamilyProperties;

typedef struct {
	char extensionName[256];
	uint32_t specVersion;
} VkExtensionProperties;

typedef struct {
	uint32_t sType;
	void *pNext;
	_Alignas(8) unsigned char properties[824]; // VkPhysicalDeviceProperties: apiVersion first
} VkPhysicalDeviceProperties2;

typedef struct {
	uint32_t sType;
	void *pNext;
	uint32_t hasPrimary, hasRender;
	int64_t primaryMajor, primaryMinor, renderMajor, renderMinor;
} VkPhysicalDeviceDrmPropertiesEXT;

typedef struct {
	uint32_t memoryTypeCount;
	struct {
		uint32_t propertyFlags, heapIndex;
	} memoryTypes[32];
	uint32_t memoryHeapCount;
	struct {
		uint64_t size;
		uint32_t flags;
	} memoryHeaps[16];
} VkPhysicalDeviceMemoryProperties;

typedef struct {
	uint32_t sType;
	void *pNext;
	uint32_t linearTilingFeatures, optimalTilingFeatures, bufferFeatures;
} VkFormatProperties2;

typedef struct {
	uint64_t drmFormatModifier;
	uint32_t drmFormatModifierPlaneCount, drmFormatModifierTilingFeatures;
} VkDrmFormatModifierPropertiesEXT;

typedef struct {
	uint32_t sType;
	void *pNext;
	uint32_t drmFormatModifierCount;
	VkDrmFormatModifierPropertiesEXT *pDrmFormatModifierProperties;
} VkDrmFormatModifierPropertiesListEXT;

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint32_t flags, imageType, format;
	uint32_t extent[3];
	uint32_t mipLevels, arrayLayers, samples, tiling, usage, sharingMode, queueFamilyIndexCount;
	const uint32_t *pQueueFamilyIndices;
	uint32_t initialLayout;
} VkImageCreateInfo;

typedef struct {
	uint64_t offset, size, rowPitch, arrayPitch, depthPitch;
} VkSubresourceLayout;

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint64_t drmFormatModifier;
	uint32_t drmFormatModifierPlaneCount;
	const VkSubresourceLayout *pPlaneLayouts;
} VkImageDrmFormatModifierExplicitCreateInfoEXT;

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint32_t handleTypes;
} VkExternalMemoryInfo; // VkExternalMemoryImageCreateInfo, VkExportMemoryAllocateInfo

typedef struct {
	uint64_t size, alignment;
	uint32_t memoryTypeBits;
} VkMemoryRequirements;

typedef struct {
	uint32_t sType;
	const void *pNext;
	VkHandle image, buffer;
} VkMemoryDedicatedAllocateInfo;

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint32_t handleType;
	int fd;
} VkImportMemoryFdInfoKHR;

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint64_t allocationSize;
	uint32_t memoryTypeIndex;
} VkMemoryAllocateInfo;

typedef struct {
	uint32_t sType;
	const void *pNext;
	VkHandle memory;
	uint32_t handleType;
} VkMemoryGetFdInfoKHR;

typedef struct {
	uint32_t sType;
	void *pNext;
	uint32_t memoryTypeBits;
} VkMemoryFdPropertiesKHR;

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint32_t flags, queueFamilyIndex;
} VkCommandPoolCreateInfo;

typedef struct {
	uint32_t sType;
	const void *pNext;
	VkHandle commandPool;
	uint32_t level, commandBufferCount;
} VkCommandBufferAllocateInfo;

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint32_t flags;
} VkFenceCreateInfo;

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint32_t flags;
	const void *pInheritanceInfo;
} VkCommandBufferBeginInfo;

typedef struct {
	uint32_t aspectMask, baseMipLevel, levelCount, baseArrayLayer, layerCount;
} VkImageSubresourceRange;

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint32_t srcAccessMask, dstAccessMask, oldLayout, newLayout, srcQueueFamilyIndex, dstQueueFamilyIndex;
	VkHandle image;
	VkImageSubresourceRange subresourceRange;
} VkImageMemoryBarrier;

typedef struct {
	uint32_t aspectMask, mipLevel, baseArrayLayer, layerCount;
} VkImageSubresourceLayers;

typedef struct {
	VkImageSubresourceLayers srcSubresource;
	int32_t srcOffset[3];
	VkImageSubresourceLayers dstSubresource;
	int32_t dstOffset[3];
	uint32_t extent[3];
} VkImageCopy;

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint32_t waitSemaphoreCount;
	const VkHandle *pWaitSemaphores;
	const uint32_t *pWaitDstStageMask;
	uint32_t commandBufferCount;
	void *const *pCommandBuffers;
	uint32_t signalSemaphoreCount;
	const VkHandle *pSignalSemaphores;
} VkSubmitInfo;

typedef struct {
	uint32_t sType;
	const void *pNext;
	uint32_t flags;
} VkSemaphoreCreateInfo;

typedef struct {
	uint32_t sType;
	const void *pNext;
	VkHandle semaphore;
	uint32_t flags, handleType;
	int fd;
} VkImportSemaphoreFdInfoKHR;

#ifndef BV_GPU_TYPES_ONLY

typedef void *(*proc_func)(void *object, const char *name);

// The Vulkan functions: of the instance, and of each device (ours and
// Godot's).
static struct {
	proc_func vkGetInstanceProcAddr;
	proc_func vkGetDeviceProcAddr;
	void (*vkGetPhysicalDeviceProperties2)(void *physical, VkPhysicalDeviceProperties2 *props);
	void (*vkGetPhysicalDeviceQueueFamilyProperties)(void *physical, uint32_t *n, VkQueueFamilyProperties *props);
	int (*vkEnumerateDeviceExtensionProperties)(void *physical, const char *layer, uint32_t *n, VkExtensionProperties *props);
	void (*vkGetPhysicalDeviceMemoryProperties)(void *physical, VkPhysicalDeviceMemoryProperties *props);
	void (*vkGetPhysicalDeviceFormatProperties2)(void *physical, uint32_t format, VkFormatProperties2 *props);
	int (*vkCreateDevice)(void *physical, const VkDeviceCreateInfo *info, const void *alloc, void **device);
} vk;

struct device_funcs {
	void (*vkGetDeviceQueue)(void *device, uint32_t family, uint32_t index, void **queue);
	int (*vkCreateImage)(void *device, const VkImageCreateInfo *info, const void *alloc, VkHandle *image);
	void (*vkDestroyImage)(void *device, VkHandle image, const void *alloc);
	void (*vkGetImageMemoryRequirements)(void *device, VkHandle image, VkMemoryRequirements *req);
	int (*vkAllocateMemory)(void *device, const VkMemoryAllocateInfo *info, const void *alloc, VkHandle *memory);
	void (*vkFreeMemory)(void *device, VkHandle memory, const void *alloc);
	int (*vkBindImageMemory)(void *device, VkHandle image, VkHandle memory, uint64_t offset);
	int (*vkGetMemoryFdKHR)(void *device, const VkMemoryGetFdInfoKHR *info, int *fd);
	int (*vkGetMemoryFdPropertiesKHR)(void *device, uint32_t type, int fd, VkMemoryFdPropertiesKHR *props);
	int (*vkCreateCommandPool)(void *device, const VkCommandPoolCreateInfo *info, const void *alloc, VkHandle *pool);
	int (*vkAllocateCommandBuffers)(void *device, const VkCommandBufferAllocateInfo *info, void **buffers);
	int (*vkCreateFence)(void *device, const VkFenceCreateInfo *info, const void *alloc, VkHandle *fence);
	int (*vkResetFences)(void *device, uint32_t n, const VkHandle *fences);
	int (*vkWaitForFences)(void *device, uint32_t n, const VkHandle *fences, uint32_t all, uint64_t timeout);
	int (*vkQueueSubmit)(void *queue, uint32_t n, const VkSubmitInfo *submits, VkHandle fence);
	int (*vkBeginCommandBuffer)(void *cmd, const VkCommandBufferBeginInfo *info);
	int (*vkEndCommandBuffer)(void *cmd);
	void (*vkCmdPipelineBarrier)(void *cmd, uint32_t src_stages, uint32_t dst_stages, uint32_t deps, uint32_t nmem, const void *mem, uint32_t nbuf, const void *buf, uint32_t nimg, const VkImageMemoryBarrier *img);
	void (*vkCmdCopyImage)(void *cmd, VkHandle src, uint32_t src_layout, VkHandle dst, uint32_t dst_layout, uint32_t n, const VkImageCopy *regions);
	int (*vkGetFenceStatus)(void *device, VkHandle fence);
	int (*vkCreateSemaphore)(void *device, const VkSemaphoreCreateInfo *info, const void *alloc, VkHandle *semaphore);
	int (*vkImportSemaphoreFdKHR)(void *device, const VkImportSemaphoreFdInfoKHR *info); // or NULL
};

static void *godot_physical, *godot_device, *our_device, *queue;
static struct device_funcs godot, ours;
static VkHandle pool;
static uint32_t family;
static VkPhysicalDeviceMemoryProperties memory;

static void copy_err(char *err, int errlen, const char *msg) {
	if (errlen <= 0) return;
	size_t n = strlen(msg);
	if (n >= (size_t)errlen) n = errlen - 1;
	memcpy(err, msg, n);
	err[n] = 0;
}

static int load_device(struct device_funcs *f, void *device, int all) {
#define DEV(name)                                                     \
	if (!(*(void **)&f->name = vk.vkGetDeviceProcAddr(device, #name))) \
		return -1;
	DEV(vkCreateImage)
	DEV(vkDestroyImage)
	DEV(vkGetImageMemoryRequirements)
	DEV(vkAllocateMemory)
	DEV(vkFreeMemory)
	DEV(vkBindImageMemory)
	if (!all) return 0;
	DEV(vkGetDeviceQueue)
	DEV(vkGetMemoryFdKHR)
	DEV(vkGetMemoryFdPropertiesKHR)
	DEV(vkCreateCommandPool)
	DEV(vkAllocateCommandBuffers)
	DEV(vkCreateFence)
	DEV(vkResetFences)
	DEV(vkWaitForFences)
	DEV(vkQueueSubmit)
	DEV(vkBeginCommandBuffer)
	DEV(vkEndCommandBuffer)
	DEV(vkCmdPipelineBarrier)
	DEV(vkCmdCopyImage)
	DEV(vkGetFenceStatus)
	DEV(vkCreateSemaphore)
#undef DEV
	*(void **)&f->vkImportSemaphoreFdKHR = vk.vkGetDeviceProcAddr(device, "vkImportSemaphoreFdKHR");
	return 0;
}

static int memory_type(uint32_t bits, uint32_t want) {
	for (uint32_t i = 0; i < memory.memoryTypeCount; i++)
		if ((bits & (1u << i)) && (memory.memoryTypes[i].propertyFlags & want) == want) return (int)i;
	for (uint32_t i = 0; i < memory.memoryTypeCount; i++)
		if (bits & (1u << i)) return (int)i;
	return -1;
}

// A shared image: made and written by our device, its memory also bound to
// an image of Godot's. Linear, so neither device keeps compression data
// beside it that the other wouldn't know of.
struct shared {
	VkHandle image, memory;             // ours
	VkHandle godot_image, godot_memory; // Godot's
};

static void free_shared(struct shared *s) {
	if (s->godot_image) godot.vkDestroyImage(godot_device, s->godot_image, NULL);
	if (s->godot_memory) godot.vkFreeMemory(godot_device, s->godot_memory, NULL);
	if (s->image) ours.vkDestroyImage(our_device, s->image, NULL);
	if (s->memory) ours.vkFreeMemory(our_device, s->memory, NULL);
	memset(s, 0, sizeof *s);
}

static int make_shared(struct shared *s, int w, int h) {
	memset(s, 0, sizeof *s);
	VkExternalMemoryInfo external = {VK_STRUCTURE_TYPE_EXTERNAL_MEMORY_IMAGE_CREATE_INFO, NULL, VK_EXTERNAL_MEMORY_HANDLE_TYPE_OPAQUE_FD};
	VkImageCreateInfo info = {
		.sType = VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO,
		.pNext = &external,
		.flags = VK_IMAGE_CREATE_MUTABLE_FORMAT, // Godot views it as sRGB too
		.imageType = VK_IMAGE_TYPE_2D,
		.format = VK_FORMAT_B8G8R8A8_UNORM,
		.extent = {w, h, 1},
		.mipLevels = 1,
		.arrayLayers = 1,
		.samples = VK_SAMPLE_COUNT_1,
		.tiling = VK_IMAGE_TILING_LINEAR,
		.usage = VK_IMAGE_USAGE_TRANSFER_DST | VK_IMAGE_USAGE_TRANSFER_SRC | VK_IMAGE_USAGE_SAMPLED,
		.initialLayout = VK_IMAGE_LAYOUT_UNDEFINED,
	};
	if (ours.vkCreateImage(our_device, &info, NULL, &s->image)) goto fail;
	VkMemoryRequirements req;
	ours.vkGetImageMemoryRequirements(our_device, s->image, &req);
	int type = memory_type(req.memoryTypeBits, VK_MEMORY_PROPERTY_DEVICE_LOCAL);
	if (type < 0) goto fail;
	VkMemoryDedicatedAllocateInfo dedicated = {VK_STRUCTURE_TYPE_MEMORY_DEDICATED_ALLOCATE_INFO, NULL, s->image, 0};
	VkExternalMemoryInfo export = {VK_STRUCTURE_TYPE_EXPORT_MEMORY_ALLOCATE_INFO, &dedicated, VK_EXTERNAL_MEMORY_HANDLE_TYPE_OPAQUE_FD};
	VkMemoryAllocateInfo alloc = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, &export, req.size, (uint32_t)type};
	if (ours.vkAllocateMemory(our_device, &alloc, NULL, &s->memory)) goto fail;
	if (ours.vkBindImageMemory(our_device, s->image, s->memory, 0)) goto fail;
	int fd = -1;
	VkMemoryGetFdInfoKHR get = {VK_STRUCTURE_TYPE_MEMORY_GET_FD_INFO_KHR, NULL, s->memory, VK_EXTERNAL_MEMORY_HANDLE_TYPE_OPAQUE_FD};
	if (ours.vkGetMemoryFdKHR(our_device, &get, &fd)) goto fail;

	if (godot.vkCreateImage(godot_device, &info, NULL, &s->godot_image)) {
		close(fd);
		goto fail;
	}
	VkMemoryRequirements greq;
	godot.vkGetImageMemoryRequirements(godot_device, s->godot_image, &greq);
	if (!(greq.memoryTypeBits & (1u << type)) || greq.size > req.size) {
		close(fd);
		goto fail;
	}
	VkMemoryDedicatedAllocateInfo gdedicated = {VK_STRUCTURE_TYPE_MEMORY_DEDICATED_ALLOCATE_INFO, NULL, s->godot_image, 0};
	VkImportMemoryFdInfoKHR import = {VK_STRUCTURE_TYPE_IMPORT_MEMORY_FD_INFO_KHR, &gdedicated, VK_EXTERNAL_MEMORY_HANDLE_TYPE_OPAQUE_FD, fd};
	VkMemoryAllocateInfo galloc = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, &import, req.size, (uint32_t)type};
	if (godot.vkAllocateMemory(godot_device, &galloc, NULL, &s->godot_memory)) { // takes fd if it succeeds
		close(fd);
		goto fail;
	}
	if (godot.vkBindImageMemory(godot_device, s->godot_image, s->godot_memory, 0)) goto fail;
	return 0;
fail:
	free_shared(s);
	return -1;
}

// Go's side: Godot's thread.

static int has_extension(VkExtensionProperties *props, uint32_t n, const char *name) {
	for (uint32_t i = 0; i < n; i++)
		if (!strcmp(props[i].extensionName, name)) return 1;
	return 0;
}

static uint64_t makedev64(uint64_t major, uint64_t minor) {
	return ((major & 0xfffff000ull) << 32) | ((major & 0xfffull) << 8) | ((minor & 0xffffff00ull) << 12) | (minor & 0xffull);
}

int bv_gpu_init(char *err, int errlen, uint64_t instance, uint64_t physical, uint64_t device, uint64_t *render_device, int *formats, uint32_t *formats_size) {
	void *vulkan = dlopen("libvulkan.so.1", RTLD_NOW | RTLD_GLOBAL);
	if (!vulkan) {
		copy_err(err, errlen, "Browser: Vulkan is not installed");
		return -1;
	}
#define SYM(lib, table, name)                                   \
	if (!(*(void **)&table.name = dlsym(lib, #name))) {         \
		copy_err(err, errlen, "Browser: " #name " is missing"); \
		return -1;                                              \
	}
	SYM(vulkan, vk, vkGetInstanceProcAddr)
#undef SYM

	void *inst = (void *)(uintptr_t)instance;
	godot_physical = (void *)(uintptr_t)physical;
	godot_device = (void *)(uintptr_t)device;
#define INST(name)                                                        \
	if (!(*(void **)&vk.name = vk.vkGetInstanceProcAddr(inst, #name)) &&  \
	    !(*(void **)&vk.name = vk.vkGetInstanceProcAddr(inst, #name "KHR"))) { \
		copy_err(err, errlen, "Browser: Vulkan has no " #name);             \
		return -1;                                                        \
	}
	INST(vkGetDeviceProcAddr)
	INST(vkGetPhysicalDeviceProperties2)
	INST(vkGetPhysicalDeviceQueueFamilyProperties)
	INST(vkEnumerateDeviceExtensionProperties)
	INST(vkGetPhysicalDeviceMemoryProperties)
	INST(vkGetPhysicalDeviceFormatProperties2)
	INST(vkCreateDevice)
#undef INST

	// The extensions our device needs, beside what Godot's has.
	static VkExtensionProperties props[512];
	uint32_t n = 512;
	vk.vkEnumerateDeviceExtensionProperties(godot_physical, NULL, &n, props);
	static const char *const needed[] = {
		"VK_KHR_external_memory_fd", "VK_EXT_external_memory_dma_buf", "VK_EXT_image_drm_format_modifier",
		"VK_EXT_queue_family_foreign", "VK_EXT_physical_device_drm",
	};
	for (size_t i = 0; i < sizeof needed / sizeof needed[0]; i++) {
		if (!has_extension(props, n, needed[i])) {
			copy_err(err, errlen, "Browser: the GPU's Vulkan driver lacks an extension the GPU route needs");
			return -1;
		}
	}

	// And, if it can, one to wait for clients' frames on the GPU.
	const char *enable[5] = {needed[0], needed[1], needed[2], needed[3]};
	int sync = has_extension(props, n, "VK_KHR_external_semaphore_fd");

	// The render node clients draw with.
	VkPhysicalDeviceDrmPropertiesEXT drm = {VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_DRM_PROPERTIES_EXT};
	VkPhysicalDeviceProperties2 properties = {VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_PROPERTIES_2, &drm};
	vk.vkGetPhysicalDeviceProperties2(godot_physical, &properties);
	uint32_t api;
	memcpy(&api, properties.properties, sizeof api);
	if (!drm.hasRender || api < ((1u << 22) | (2u << 12))) { // Vulkan 1.2
		copy_err(err, errlen, "Browser: the GPU has no render node, or too old a Vulkan");
		return -1;
	}
	*render_device = makedev64((uint64_t)drm.renderMajor, (uint64_t)drm.renderMinor);
	vk.vkGetPhysicalDeviceMemoryProperties(godot_physical, &memory);

	// Our device, on the same GPU.
	VkQueueFamilyProperties families[16];
	uint32_t nf = 16;
	vk.vkGetPhysicalDeviceQueueFamilyProperties(godot_physical, &nf, families);
	for (family = 0; family < nf && !(families[family].queueFlags & (VK_QUEUE_GRAPHICS | VK_QUEUE_COMPUTE)); family++) {}
	if (family == nf) {
		copy_err(err, errlen, "Browser: the GPU has no queue to copy with");
		return -1;
	}
	float priority = 0.5f;
	VkDeviceQueueCreateInfo queue_info = {VK_STRUCTURE_TYPE_DEVICE_QUEUE_CREATE_INFO, NULL, 0, family, 1, &priority};
	VkDeviceCreateInfo device_info = {
		.sType = VK_STRUCTURE_TYPE_DEVICE_CREATE_INFO,
		.queueCreateInfoCount = 1,
		.pQueueCreateInfos = &queue_info,
		.enabledExtensionCount = 4,
		.ppEnabledExtensionNames = enable,
	};
	if (sync) enable[device_info.enabledExtensionCount++] = "VK_KHR_external_semaphore_fd";
	if (vk.vkCreateDevice(godot_physical, &device_info, NULL, &our_device)) {
		copy_err(err, errlen, "Browser: Vulkan could not make a device to copy pages with");
		return -1;
	}
	if (load_device(&ours, our_device, 1) || load_device(&godot, godot_device, 0)) {
		copy_err(err, errlen, "Browser: Vulkan lacks a function the GPU route needs");
		return -1;
	}
	ours.vkGetDeviceQueue(our_device, family, 0, &queue);
	if (!sync) ours.vkImportSemaphoreFdKHR = NULL;
	VkCommandPoolCreateInfo pool_info = {VK_STRUCTURE_TYPE_COMMAND_POOL_CREATE_INFO, NULL, VK_COMMAND_POOL_CREATE_RESET_COMMAND_BUFFER, family};
	if (ours.vkCreateCommandPool(our_device, &pool_info, NULL, &pool)) {
		copy_err(err, errlen, "Browser: Vulkan could not make what it copies pages with");
		return -1;
	}

	// Can Godot's device share our images?
	struct shared trial;
	if (make_shared(&trial, 16, 16)) {
		copy_err(err, errlen, "Browser: Godot's Vulkan device can't share images");
		return -1;
	}
	free_shared(&trial);

	// The modifiers our device can import (and copy from) BGRA in.
	VkDrmFormatModifierPropertiesEXT mods[64];
	VkDrmFormatModifierPropertiesListEXT list = {VK_STRUCTURE_TYPE_DRM_FORMAT_MODIFIER_PROPERTIES_LIST_EXT, NULL, 64, mods};
	VkFormatProperties2 format = {VK_STRUCTURE_TYPE_FORMAT_PROPERTIES_2, &list};
	vk.vkGetPhysicalDeviceFormatProperties2(godot_physical, VK_FORMAT_B8G8R8A8_UNORM, &format);
	struct {
		uint32_t format, pad;
		uint64_t modifier;
	} table[128];
	uint32_t nt = 0;
	static const uint32_t fourccs[] = {0x34325241 /* ARGB8888 */, 0x34325258 /* XRGB8888 */};
	for (int f = 0; f < 2; f++) {
		for (uint32_t i = 0; i < list.drmFormatModifierCount && i < 64 && nt < 128; i++) {
			if (mods[i].drmFormatModifierPlaneCount != 1 || !(mods[i].drmFormatModifierTilingFeatures & VK_FORMAT_FEATURE_TRANSFER_SRC)) continue;
			table[nt].format = fourccs[f];
			table[nt].pad = 0;
			table[nt].modifier = mods[i].drmFormatModifier;
			nt++;
		}
	}
	if (!nt) {
		copy_err(err, errlen, "Browser: Vulkan can import no BGRA dmabufs");
		return -1;
	}
	int fd = memfd_create("gd-browser-formats", MFD_CLOEXEC);
	*formats_size = nt * sizeof table[0];
	if (fd < 0 || write(fd, table, *formats_size) != (ssize_t)*formats_size) {
		if (fd >= 0) close(fd);
		copy_err(err, errlen, "Browser: could not share the dmabuf formats");
		return -1;
	}
	*formats = fd;
	return 0;
}

// A layer's images, and the dmabufs its frames came in, imported.
#define IMPORTS 6
static struct {
	struct shared ring[BV_GPU_RING];
	int w, h, next;
	// Its copy on the GPU, if busy, into image copying.
	void *cmd;
	VkHandle fence, wait; // wait: a semaphore, for clients' frames
	int busy, copying;
	struct {
		uint64_t serial;
		VkHandle image, memory;
		unsigned used;
	} imports[IMPORTS];
	unsigned uses;
} layers[BV_GPU_LAYERS];

// Images Godot may still draw, until their frames are done.
#define GRAVES (BV_GPU_LAYERS * BV_GPU_RING)
static struct {
	struct shared s;
	int age;
} graves[GRAVES];

static void bury(struct shared *s) {
	if (!s->image) return;
	for (int i = 0; i < GRAVES; i++) {
		if (!graves[i].s.image) {
			graves[i].s = *s;
			graves[i].age = 0;
			memset(s, 0, sizeof *s);
			return;
		}
	}
	free_shared(s); // a leak would be worse than a glitch
}

void bv_gpu_tick(void) {
	for (int i = 0; i < GRAVES; i++)
		if (graves[i].s.image && ++graves[i].age > 8) free_shared(&graves[i].s);
}

static void drop_imports(int v) {
	for (int i = 0; i < IMPORTS; i++) {
		if (layers[v].imports[i].image) ours.vkDestroyImage(our_device, layers[v].imports[i].image, NULL);
		if (layers[v].imports[i].memory) ours.vkFreeMemory(our_device, layers[v].imports[i].memory, NULL);
		memset(&layers[v].imports[i], 0, sizeof layers[v].imports[i]);
	}
}

// A dmabuf: one plane, of the compositor's.
struct buffer {
	int fd;
	uint32_t offset, stride;
	uint64_t modifier;
	int w, h;
	uint64_t serial;
};

static VkHandle import(int v, const struct buffer *b) {
	int oldest = 0;
	for (int i = 0; i < IMPORTS; i++) {
		if (layers[v].imports[i].image && layers[v].imports[i].serial == b->serial) {
			layers[v].imports[i].used = ++layers[v].uses;
			return layers[v].imports[i].image;
		}
		if (layers[v].imports[i].used < layers[v].imports[oldest].used) oldest = i;
	}
	if (layers[v].imports[oldest].image) {
		ours.vkDestroyImage(our_device, layers[v].imports[oldest].image, NULL);
		ours.vkFreeMemory(our_device, layers[v].imports[oldest].memory, NULL);
		memset(&layers[v].imports[oldest], 0, sizeof layers[v].imports[oldest]);
	}
	VkSubresourceLayout plane = {.offset = b->offset, .rowPitch = b->stride};
	VkImageDrmFormatModifierExplicitCreateInfoEXT modifier = {VK_STRUCTURE_TYPE_IMAGE_DRM_FORMAT_MODIFIER_EXPLICIT_CREATE_INFO_EXT, NULL, b->modifier, 1, &plane};
	VkExternalMemoryInfo external = {VK_STRUCTURE_TYPE_EXTERNAL_MEMORY_IMAGE_CREATE_INFO, &modifier, VK_EXTERNAL_MEMORY_HANDLE_TYPE_DMA_BUF};
	VkImageCreateInfo info = {
		.sType = VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO,
		.pNext = &external,
		.imageType = VK_IMAGE_TYPE_2D,
		.format = VK_FORMAT_B8G8R8A8_UNORM,
		.extent = {b->w, b->h, 1},
		.mipLevels = 1,
		.arrayLayers = 1,
		.samples = VK_SAMPLE_COUNT_1,
		.tiling = VK_IMAGE_TILING_DRM_FORMAT_MODIFIER_EXT,
		.usage = VK_IMAGE_USAGE_TRANSFER_SRC,
		.initialLayout = VK_IMAGE_LAYOUT_UNDEFINED,
	};
	VkHandle image = 0, mem = 0;
	if (ours.vkCreateImage(our_device, &info, NULL, &image)) return 0;
	VkMemoryFdPropertiesKHR fd_props = {VK_STRUCTURE_TYPE_MEMORY_FD_PROPERTIES_KHR};
	VkMemoryRequirements req;
	ours.vkGetImageMemoryRequirements(our_device, image, &req);
	int fd = dup(b->fd);
	if (fd < 0 || ours.vkGetMemoryFdPropertiesKHR(our_device, VK_EXTERNAL_MEMORY_HANDLE_TYPE_DMA_BUF, fd, &fd_props)) goto fail;
	int type = memory_type(req.memoryTypeBits & fd_props.memoryTypeBits, 0);
	if (type < 0) goto fail;
	VkMemoryDedicatedAllocateInfo dedicated = {VK_STRUCTURE_TYPE_MEMORY_DEDICATED_ALLOCATE_INFO, NULL, image, 0};
	VkImportMemoryFdInfoKHR import_info = {VK_STRUCTURE_TYPE_IMPORT_MEMORY_FD_INFO_KHR, &dedicated, VK_EXTERNAL_MEMORY_HANDLE_TYPE_DMA_BUF, fd};
	VkMemoryAllocateInfo alloc = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, &import_info, req.size, (uint32_t)type};
	if (ours.vkAllocateMemory(our_device, &alloc, NULL, &mem)) goto fail;
	fd = -1; // Vulkan's
	if (ours.vkBindImageMemory(our_device, image, mem, 0)) goto fail;
	layers[v].imports[oldest].serial = b->serial;
	layers[v].imports[oldest].image = image;
	layers[v].imports[oldest].memory = mem;
	layers[v].imports[oldest].used = ++layers[v].uses;
	return image;
fail:
	if (fd >= 0) close(fd);
	if (mem) ours.vkFreeMemory(our_device, mem, NULL);
	ours.vkDestroyImage(our_device, image, NULL);
	return 0;
}

static void barrier(void *cmd, VkHandle image, uint32_t from, uint32_t to, uint32_t src_family, uint32_t dst_family) {
	VkImageMemoryBarrier b = {
		.sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER,
		.srcAccessMask = VK_ACCESS_MEMORY_WRITE,
		.dstAccessMask = VK_ACCESS_MEMORY_READ | VK_ACCESS_MEMORY_WRITE,
		.oldLayout = from,
		.newLayout = to,
		.srcQueueFamilyIndex = src_family,
		.dstQueueFamilyIndex = dst_family,
		.image = image,
		.subresourceRange = {VK_IMAGE_ASPECT_COLOR, 0, 1, 0, 1},
	};
	ours.vkCmdPipelineBarrier(cmd, VK_PIPELINE_STAGE_ALL_COMMANDS, VK_PIPELINE_STAGE_ALL_COMMANDS, 0, 0, NULL, 0, NULL, 1, &b);
}

// copy_frame starts copying src into dst, on the GPU: once wait is
// signaled, if it's not 0; until fence is.
static int copy_frame(void *cmd, VkHandle fence, VkHandle wait, VkHandle src, VkHandle dst, int w, int h) {
	VkCommandBufferBeginInfo begin = {VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO, NULL, VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT};
	if (ours.vkBeginCommandBuffer(cmd, &begin)) return -1;
	barrier(cmd, src, VK_IMAGE_LAYOUT_GENERAL, VK_IMAGE_LAYOUT_TRANSFER_SRC_OPTIMAL, VK_QUEUE_FAMILY_FOREIGN_EXT, family);
	barrier(cmd, dst, VK_IMAGE_LAYOUT_UNDEFINED, VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL, VK_QUEUE_FAMILY_IGNORED, VK_QUEUE_FAMILY_IGNORED);
	VkImageCopy region = {{VK_IMAGE_ASPECT_COLOR, 0, 0, 1}, {0, 0, 0}, {VK_IMAGE_ASPECT_COLOR, 0, 0, 1}, {0, 0, 0}, {w, h, 1}};
	ours.vkCmdCopyImage(cmd, src, VK_IMAGE_LAYOUT_TRANSFER_SRC_OPTIMAL, dst, VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL, 1, &region);
	barrier(cmd, src, VK_IMAGE_LAYOUT_TRANSFER_SRC_OPTIMAL, VK_IMAGE_LAYOUT_GENERAL, family, VK_QUEUE_FAMILY_FOREIGN_EXT);
	barrier(cmd, dst, VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL, VK_IMAGE_LAYOUT_GENERAL, VK_QUEUE_FAMILY_IGNORED, VK_QUEUE_FAMILY_IGNORED);
	if (ours.vkEndCommandBuffer(cmd)) return -1;
	uint32_t stage = VK_PIPELINE_STAGE_TRANSFER;
	VkSubmitInfo submit = {.sType = VK_STRUCTURE_TYPE_SUBMIT_INFO, .commandBufferCount = 1, .pCommandBuffers = &cmd};
	if (wait) {
		submit.waitSemaphoreCount = 1;
		submit.pWaitSemaphores = &wait;
		submit.pWaitDstStageMask = &stage;
	}
	if (ours.vkResetFences(our_device, 1, &fence)) return -1;
	return ours.vkQueueSubmit(queue, 1, &submit, fence) ? -1 : 0;
}

// The dmabuf ioctl that exports its fences as a sync file (linux/dma-buf.h).
struct dma_buf_export_sync_file {
	uint32_t flags; // DMA_BUF_SYNC_READ: 1
	int32_t fd;
};
#define DMA_BUF_IOCTL_EXPORT_SYNC_FILE 0xc0086202u
int ioctl(int fd, unsigned long request, ...);

// client_done is a semaphore that a client's frame in the dmabuf fd will
// signal once drawn, or 0 if it's drawn already; or -1 if it's not, and
// can only be waited for here.
static VkHandle client_done(int v, int fd) {
	if (ours.vkImportSemaphoreFdKHR && layers[v].wait) {
		struct dma_buf_export_sync_file e = {1, -1};
		if (ioctl(fd, DMA_BUF_IOCTL_EXPORT_SYNC_FILE, &e) == 0 && e.fd >= 0) {
			VkImportSemaphoreFdInfoKHR info = {VK_STRUCTURE_TYPE_IMPORT_SEMAPHORE_FD_INFO_KHR, NULL, layers[v].wait, VK_SEMAPHORE_IMPORT_TEMPORARY, VK_EXTERNAL_SEMAPHORE_HANDLE_TYPE_SYNC_FD, e.fd};
			if (ours.vkImportSemaphoreFdKHR(our_device, &info) == 0) return layers[v].wait; // takes e.fd
			close(e.fd);
		}
	}
	struct pollfd p = {fd, POLLIN, 0};
	return poll(&p, 1, 0) == 0 ? (VkHandle)-1 : 0;
}

// ready readies layer v to copy with: a command buffer, fence and
// semaphore of its own.
static int ready(int v) {
	if (layers[v].cmd) return 0;
	VkCommandBufferAllocateInfo cmd_info = {VK_STRUCTURE_TYPE_COMMAND_BUFFER_ALLOCATE_INFO, NULL, pool, 0 /* primary */, 1};
	VkFenceCreateInfo fence_info = {VK_STRUCTURE_TYPE_FENCE_CREATE_INFO};
	VkSemaphoreCreateInfo sem_info = {VK_STRUCTURE_TYPE_SEMAPHORE_CREATE_INFO};
	if (ours.vkCreateFence(our_device, &fence_info, NULL, &layers[v].fence)) return -1;
	if (ours.vkCreateSemaphore(our_device, &sem_info, NULL, &layers[v].wait)) layers[v].wait = 0;
	if (ours.vkAllocateCommandBuffers(our_device, &cmd_info, &layers[v].cmd)) {
		layers[v].cmd = NULL;
		return -1;
	}
	return 0;
}

int bv_gpu_copy(int v, int fd, uint32_t offset, uint32_t stride, uint64_t modifier, int w, int h, uint64_t serial) {
	if (v < 0 || v >= BV_GPU_LAYERS || !our_device || fd < 0 || ready(v)) return 0;
	if (layers[v].busy) return 8;
	struct buffer buffer = {fd, offset, stride, modifier, w, h, serial};
	const struct buffer *b = &buffer;
	VkHandle wait = client_done(v, fd);
	if (wait == (VkHandle)-1) return 8;
	int result = 0;
	if (layers[v].w != b->w || layers[v].h != b->h || !layers[v].ring[0].image) {
		for (int i = 0; i < BV_GPU_RING; i++) bury(&layers[v].ring[i]);
		layers[v].w = layers[v].h = 0;
		layers[v].next = 0;
		int ok = 1;
		for (int i = 0; i < BV_GPU_RING && ok; i++) ok = make_shared(&layers[v].ring[i], b->w, b->h) == 0;
		if (!ok) {
			for (int i = 0; i < BV_GPU_RING; i++) free_shared(&layers[v].ring[i]);
			return 0;
		}
		layers[v].w = b->w;
		layers[v].h = b->h;
		result = 2;
	}
	VkHandle src = import(v, b);
	int i = layers[v].next;
	if (!src || copy_frame(layers[v].cmd, layers[v].fence, wait, src, layers[v].ring[i].image, b->w, b->h)) return result;
	layers[v].busy = 1;
	layers[v].copying = i;
	return result | 4;
}

int bv_gpu_done(int v, int *slot) {
	if (v < 0 || v >= BV_GPU_LAYERS || !layers[v].busy) return -1;
	int status = ours.vkGetFenceStatus(our_device, layers[v].fence);
	if (status == VK_NOT_READY) return 0;
	layers[v].busy = 0;
	if (status != VK_SUCCESS) return -1;
	*slot = layers[v].copying;
	layers[v].next = (layers[v].copying + 1) % BV_GPU_RING;
	return 1;
}

uint64_t bv_gpu_image(int v, int i) {
	if (v < 0 || v >= BV_GPU_LAYERS || i < 0 || i >= BV_GPU_RING) return 0;
	return layers[v].ring[i].godot_image;
}

void bv_gpu_close(int v) {
	if (v < 0 || v >= BV_GPU_LAYERS || !our_device) return;
	if (layers[v].busy) {
		ours.vkWaitForFences(our_device, 1, &layers[v].fence, 1, 1000000000ull);
		layers[v].busy = 0;
	}
	for (int i = 0; i < BV_GPU_RING; i++) bury(&layers[v].ring[i]);
	layers[v].w = layers[v].h = 0;
	layers[v].next = 0;
	drop_imports(v);
}

#endif // BV_GPU_TYPES_ONLY
