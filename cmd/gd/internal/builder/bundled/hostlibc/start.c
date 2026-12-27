/* start.c is where a Linux program with the engine linked in starts.
 *
 * The program is linked against glibc 2.17 but, unlike an ordinary dynamically
 * linked program, does not name the dynamic loader it needs (PT_INTERP): that
 * is a fixed path, which either a glibc or a musl system has, never both. The
 * kernel therefore starts the program here, with nothing relocated and no libc,
 * and this maps a loader and jumps to it, as the kernel would have:
 *
 *   1. the host's, glibc's or musl's, which is found by asking /bin/sh for the
 *      one that it uses (NixOS and others have theirs somewhere of their own)
 *      and then in the usual places. The host's libc is then the only one of
 *      the process, so its libraries (GL, Vulkan, X11, Wayland) load and are
 *      called as they are by any other program of that system.
 *   2. where there is neither, musl's, which is embedded here. musl's libc.so is
 *      both the loader and the libc. If the host has a libc that is neither of
 *      them, its libraries are then loaded beside it, see compat.c.
 *
 * GRAPHICS_GD_LOADER is for testing: the path of a loader to use, or "embedded".
 *
 * Nothing here may call libc, or be compiled into a call of it: see
 * hostlibc.go for the flags.
 */
#include <elf.h>

typedef unsigned long word;
typedef unsigned char byte;

#if defined(__x86_64__)
#define MACHINE EM_X86_64
#define GLIBC_LOADER "/lib64/ld-linux-x86-64.so.2"
#define MUSL_LOADER "/lib/ld-musl-x86_64.so.1"
enum { SYS_write = 1, SYS_close = 3, SYS_mmap = 9, SYS_mprotect = 10, SYS_munmap = 11, SYS_pread64 = 17, SYS_exit_group = 231, SYS_openat = 257 };

static long sys(long n, long a, long b, long c, long d, long e, long f) {
	long result;
	register long r10 __asm__("r10") = d;
	register long r8 __asm__("r8") = e;
	register long r9 __asm__("r9") = f;
	__asm__ volatile("syscall" : "=a"(result) : "a"(n), "D"(a), "S"(b), "d"(c), "r"(r10), "r"(r8), "r"(r9) : "rcx", "r11", "memory");
	return result;
}

static void sync_code(word start, word end) {} /* the caches are coherent. */

/* rdx is a function for the program to call at exit, there is none. */
__asm__(
	".text\n.globl gd_start\n.type gd_start,@function\ngd_start:\n"
	"	xor %ebp, %ebp\n"
	"	mov %rsp, %rbx\n"
	"	mov %rsp, %rdi\n"
	"	and $-16, %rsp\n"
	"	call gd_start_loader\n"
	"	mov %rbx, %rsp\n"
	"	xor %edx, %edx\n"
	"	jmp *%rax\n"
	".size gd_start, .-gd_start\n");
#elif defined(__aarch64__)
#define MACHINE EM_AARCH64
#define GLIBC_LOADER "/lib/ld-linux-aarch64.so.1"
#define MUSL_LOADER "/lib/ld-musl-aarch64.so.1"
enum { SYS_openat = 56, SYS_close = 57, SYS_write = 64, SYS_pread64 = 67, SYS_exit_group = 94, SYS_munmap = 215, SYS_mmap = 222, SYS_mprotect = 226 };

static long sys(long n, long a, long b, long c, long d, long e, long f) {
	register long x8 __asm__("x8") = n;
	register long x0 __asm__("x0") = a;
	register long x1 __asm__("x1") = b;
	register long x2 __asm__("x2") = c;
	register long x3 __asm__("x3") = d;
	register long x4 __asm__("x4") = e;
	register long x5 __asm__("x5") = f;
	__asm__ volatile("svc 0" : "+r"(x0) : "r"(x8), "r"(x1), "r"(x2), "r"(x3), "r"(x4), "r"(x5) : "memory", "cc");
	return x0;
}

/* code that was written as data is not yet what the CPU would execute. */
static void sync_code(word start, word end) {
	word ctr;
	__asm__ volatile("mrs %0, ctr_el0" : "=r"(ctr));
	word dline = 4UL << ((ctr >> 16) & 15), iline = 4UL << (ctr & 15);
	for (word p = start & -dline; p < end; p += dline) __asm__ volatile("dc cvau, %0" : : "r"(p) : "memory");
	__asm__ volatile("dsb ish" : : : "memory");
	for (word p = start & -iline; p < end; p += iline) __asm__ volatile("ic ivau, %0" : : "r"(p) : "memory");
	__asm__ volatile("dsb ish\n\tisb" : : : "memory");
}

/* x0 is a function for the program to call at exit, there is none. */
__asm__(
	".text\n.globl gd_start\n.type gd_start,%function\ngd_start:\n"
	"	mov x29, #0\n"
	"	mov x30, #0\n"
	"	mov x19, sp\n"
	"	mov x0, sp\n"
	"	bl gd_start_loader\n"
	"	mov sp, x19\n"
	"	mov x16, x0\n"
	"	mov x0, #0\n"
	"	br x16\n"
	".size gd_start, .-gd_start\n");
#else
#error "a Linux program cannot be built for this architecture"
#endif

enum { PROT_R = 1, PROT_W = 2, PROT_X = 4, PRIVATE = 0x02, FIXED = 0x10, ANONYMOUS = 0x20, CWD = -100, CLOEXEC = 02000000 };
enum { MAX_HEADERS = 64, MAX_PATH = 4096 };

#define FAILED(result) ((word)(result) > -4096UL)

/* EMBEDDED_LIBC is the path of musl's libc.so. */
__asm__(
	".section .rodata.gd_libc,\"a\"\n.balign 16\n"
	"gd_libc:\n.incbin \"" EMBEDDED_LIBC "\"\n"
	"gd_libc_end:\n.byte 0\n.text\n");
extern const byte gd_libc[] __attribute__((visibility("hidden"))), gd_libc_end[] __attribute__((visibility("hidden")));

/* Whether the program runs on the musl that it has along, for compat.c. */
__attribute__((visibility("hidden"))) int gd_start_embedded;

extern void _start(void); /* the C runtime's, which the loader is to call. */

/* volatile keeps these from being compiled into calls of memcpy and strlen. */
static void copy(void *into, const void *from, word size) {
	volatile byte *to = into;
	const volatile byte *src = from;
	for (word i = 0; i < size; i++) to[i] = src[i];
}

static word length(const char *text) {
	const volatile char *s = text;
	word n = 0;
	while (s[n]) n++;
	return n;
}

static int has_prefix(const char *text, const char *prefix) {
	const volatile char *s = text;
	for (; *prefix; s++, prefix++)
		if (*s != *prefix) return 0;
	return 1;
}

static const char *base_name(const char *path) {
	const char *base = path;
	for (; *path; path++)
		if (*path == '/') base = path + 1;
	return base;
}

static void say(const char *text) { sys(SYS_write, 2, (long)text, length(text), 0, 0, 0); }

static int is_musl(const char *loader) { return has_prefix(base_name(loader), "ld-musl"); }

/* is_supported is false for the loaders of other libcs: Android's is
 * /system/bin/linker64, uClibc's is ld64-uClibc.so. */
static int is_supported(const char *loader) {
	return *loader == '/' && (is_musl(loader) || has_prefix(base_name(loader), "ld-linux"));
}

/* image is an ELF file, or one in memory if fd is negative. */
struct image {
	int fd;
	const byte *data;
	word size;
	Elf64_Ehdr header;
	Elf64_Phdr segments[MAX_HEADERS];
};

static int read_at(struct image *image, void *into, word size, word offset) {
	if (image->fd < 0) {
		if (offset > image->size || size > image->size - offset) return 0;
		copy(into, image->data + offset, size);
		return 1;
	}
	for (word done = 0; done < size;) {
		long n = sys(SYS_pread64, image->fd, (long)into + done, size - done, offset + done, 0, 0);
		if (n == -4) continue; /* EINTR */
		if (n <= 0) return 0;
		done += n;
	}
	return 1;
}

static int read_headers(struct image *image) {
	Elf64_Ehdr *h = &image->header;
	return read_at(image, h, sizeof *h, 0) &&
		h->e_ident[0] == 0x7f && h->e_ident[1] == 'E' && h->e_ident[2] == 'L' && h->e_ident[3] == 'F' &&
		h->e_ident[4] == ELFCLASS64 && h->e_ident[5] == ELFDATA2LSB && h->e_machine == MACHINE &&
		h->e_phentsize == sizeof *image->segments && h->e_phnum <= MAX_HEADERS &&
		read_at(image, image->segments, h->e_phnum * sizeof *image->segments, h->e_phoff);
}

static int open_image(struct image *image, const char *path) {
	image->fd = -1;
	image->data = 0;
	image->size = 0;
	long fd = sys(SYS_openat, CWD, (long)path, CLOEXEC, 0, 0, 0);
	if (FAILED(fd)) return 0;
	image->fd = fd;
	if (read_headers(image)) return 1;
	sys(SYS_close, fd, 0, 0, 0, 0, 0);
	return 0;
}

/* shell_loader reads the path of the loader that /bin/sh names. */
static int shell_loader(struct image *image, char path[MAX_PATH]) {
	if (!open_image(image, "/bin/sh")) return 0;
	int found = 0;
	for (int i = 0; i < image->header.e_phnum; i++) {
		Elf64_Phdr *segment = &image->segments[i];
		if (segment->p_type != PT_INTERP || segment->p_filesz < 2 || segment->p_filesz > MAX_PATH) continue;
		found = read_at(image, path, segment->p_filesz, segment->p_offset) && path[segment->p_filesz - 1] == 0;
	}
	sys(SYS_close, image->fd, 0, 0, 0, 0, 0);
	return found && is_supported(path);
}

/* has_beside is whether there is a file of that name in the directory of path. */
static int has_beside(const char *path, const char *name) {
	char file[MAX_PATH + 16];
	word directory = base_name(path) - path, size = length(name) + 1;
	if (directory + size > sizeof file) return 0;
	copy(file, path, directory);
	copy(file + directory, name, size);
	long fd = sys(SYS_openat, CWD, (long)file, CLOEXEC, 0, 0, 0);
	if (FAILED(fd)) return 0;
	sys(SYS_close, fd, 0, 0, 0, 0, 0);
	return 1;
}

/* is_partial is true for a glibc without all of the libraries that the program
 * needs of it (busybox's image has only some): its loader would exit. Where glibc
 * is not beside its loader there is no telling, and it is taken to be whole. */
static int is_partial(const char *loader) {
	return !is_musl(loader) && has_beside(loader, "libc.so.6") && !has_beside(loader, "libdl.so.2");
}

/* map_image maps the image and returns where it is, or 0. */
static word map_image(struct image *image, word page) {
	word low = -1UL, high = 0;
	for (int i = 0; i < image->header.e_phnum; i++) {
		Elf64_Phdr *segment = &image->segments[i];
		if (segment->p_type != PT_LOAD) continue;
		if (segment->p_vaddr < low) low = segment->p_vaddr;
		if (segment->p_vaddr + segment->p_memsz > high) high = segment->p_vaddr + segment->p_memsz;
	}
	if (image->header.e_type != ET_DYN || low >= high) return 0;
	low &= -page;
	high = (high + page - 1) & -page;
	long reserved = sys(SYS_mmap, 0, high - low, 0, PRIVATE | ANONYMOUS, -1, 0);
	if (FAILED(reserved)) return 0;
	word base = reserved - low;
	for (int i = 0; i < image->header.e_phnum; i++) {
		Elf64_Phdr *segment = &image->segments[i];
		if (segment->p_type != PT_LOAD) continue;
		int prot = (segment->p_flags & PF_R ? PROT_R : 0) | (segment->p_flags & PF_W ? PROT_W : 0) | (segment->p_flags & PF_X ? PROT_X : 0);
		word start = base + segment->p_vaddr, first = start & -page;
		word file_end = start + segment->p_filesz, file_pages = (file_end + page - 1) & -page;
		word end = (start + segment->p_memsz + page - 1) & -page;
		if (image->fd < 0) {
			if (FAILED(sys(SYS_mprotect, first, end - first, PROT_R | PROT_W, 0, 0, 0)) ||
				!read_at(image, (void *)start, segment->p_filesz, segment->p_offset)) goto failed;
			if (prot & PROT_X) sync_code(start, file_end);
			if (FAILED(sys(SYS_mprotect, first, end - first, prot, 0, 0, 0))) goto failed;
			continue;
		}
		if (segment->p_filesz) {
			if (FAILED(sys(SYS_mmap, first, file_pages - first, prot, PRIVATE | FIXED, image->fd, segment->p_offset & -page))) goto failed;
			if (prot & PROT_W)
				for (volatile byte *p = (byte *)file_end; p < (byte *)file_pages; p++) *p = 0;
		} else {
			file_pages = first;
		}
		if (end > file_pages && FAILED(sys(SYS_mprotect, file_pages, end - file_pages, prot, 0, 0, 0))) goto failed;
	}
	return base;
failed:
	sys(SYS_munmap, reserved, high - low, 0, 0, 0, 0);
	return 0;
}

/* provide_for_musl points the program's dependencies on the parts of glibc
 * that musl's loader does not know by name at libc.so.6, which it does: musl's
 * libc has what is in them. */
static void provide_for_musl(Elf64_Dyn *dynamic) {
	const char *strings = 0;
	word libc = 0;
	for (Elf64_Dyn *d = dynamic; d->d_tag != DT_NULL; d++)
		if (d->d_tag == DT_STRTAB) strings = (const char *)d->d_un.d_ptr;
	if (!strings) return;
	for (Elf64_Dyn *d = dynamic; d->d_tag != DT_NULL; d++)
		if (d->d_tag == DT_NEEDED && has_prefix(strings + d->d_un.d_val, "libc.so.")) libc = d->d_un.d_val;
	if (!libc) return;
	for (Elf64_Dyn *d = dynamic; d->d_tag != DT_NULL; d++)
		if (d->d_tag == DT_NEEDED && (has_prefix(strings + d->d_un.d_val, "ld-linux") || has_prefix(strings + d->d_un.d_val, "libresolv.so.")))
			d->d_un.d_val = libc;
}

/* gd_start_loader maps a loader and returns where to jump to. The stack is as
 * the kernel left it: argc, argv, 0, envp, 0 and the auxiliary vector, which is
 * changed to say what it would if the kernel had mapped the loader. */
__attribute__((used, visibility("hidden"))) word gd_start_loader(word *stack) {
	static struct image image;
	static char path[MAX_PATH];
	static Elf64_Phdr headers[MAX_HEADERS + 1];

	char **env = (char **)(stack + stack[0] + 2);
	const char *asked = 0;
	int nix = 0;
	for (; *env; env++) {
		if (has_prefix(*env, "GRAPHICS_GD_LOADER=") && (*env)[19]) asked = *env + 19;
		if (has_prefix(*env, "NIX_LD_LIBRARY_PATH=")) nix = 1;
	}
	word *auxiliary = (word *)(env + 1), page = 4096, count = 0;
	const Elf64_Phdr *own = 0;
	for (word *a = auxiliary; a[0] != AT_NULL; a += 2) {
		if (a[0] == AT_PAGESZ) page = a[1];
		if (a[0] == AT_PHDR) own = (const Elf64_Phdr *)a[1];
		if (a[0] == AT_PHNUM) count = a[1];
		if (a[0] == AT_SECURE && a[1]) asked = 0;
	}

	word base = 0;
	const char *loader = 0;
	if (asked) {
		if (*asked == '/') {
			loader = asked;
			if (open_image(&image, loader)) base = map_image(&image, page);
			if (!base) goto failed;
		}
	} else {
		/* nix-ld (NixOS's own way to run programs that were built elsewhere)
		 * is a loader at the usual path, that hands over to the real one and
		 * has it look in NIX_LD_LIBRARY_PATH, without which that finds none
		 * of the libraries for graphics. */
		const char *candidates[] = {nix ? GLIBC_LOADER : 0, shell_loader(&image, path) ? path : 0, GLIBC_LOADER, MUSL_LOADER};
		for (int i = 0; i < 4 && !base; i++) {
			if (!candidates[i] || is_partial(candidates[i]) || !open_image(&image, candidates[i])) continue;
			loader = candidates[i];
			if (!(base = map_image(&image, page))) sys(SYS_close, image.fd, 0, 0, 0, 0, 0);
		}
	}
	if (base) {
		sys(SYS_close, image.fd, 0, 0, 0, 0, 0);
	} else {
		loader = MUSL_LOADER; /* what musl reads its library path by. */
		gd_start_embedded = 1;
		image.fd = -1;
		image.data = gd_libc;
		image.size = gd_libc_end - gd_libc;
		if (!read_headers(&image) || !(base = map_image(&image, page))) goto failed;
		/* What these name is for the host's libc, and musl would exit for
		 * failing to load it (Termux preloads a library of Android's).
		 * compat.c puts them back, for the programs that this one starts. */
		for (env = (char **)(stack + stack[0] + 2); *env; env++)
			if (has_prefix(*env, "LD_PRELOAD=") || has_prefix(*env, "LD_LIBRARY_PATH=")) **env = 'l';
	}

	/* glibc's loader expects a program that it was started for to name it, so
	 * it is shown program headers that do. */
	if (!own || !count || count > MAX_HEADERS) goto failed;
	word n = 0;
	for (word i = 0; i < count; i++) {
		Elf64_Phdr *header = &headers[n++];
		copy(header, &own[i], sizeof *header);
		if (header->p_type == PT_DYNAMIC && is_musl(loader)) provide_for_musl((Elf64_Dyn *)header->p_vaddr);
		if (header->p_type != PT_PHDR) continue;
		header->p_vaddr = header->p_paddr = (word)headers;
		header->p_filesz = header->p_memsz = (count + 1) * sizeof *headers;
		Elf64_Phdr *names = &headers[n++];
		names->p_type = PT_INTERP;
		names->p_flags = PF_R;
		names->p_offset = 0;
		names->p_vaddr = names->p_paddr = (word)loader;
		names->p_filesz = names->p_memsz = length(loader) + 1;
		names->p_align = 1;
	}
	if (n != count + 1) goto failed; /* the linker always makes one PT_PHDR. */
	for (word *a = auxiliary; a[0] != AT_NULL; a += 2) {
		if (a[0] == AT_PHDR) a[1] = (word)headers;
		if (a[0] == AT_PHNUM) a[1] = n;
		if (a[0] == AT_BASE) a[1] = base;
		if (a[0] == AT_ENTRY) a[1] = (word)_start;
	}
	return base + image.header.e_entry;

failed:
	say("graphics.gd: cannot start the dynamic loader ");
	say(loader ? loader : "(none)");
	say("\n");
	for (;;) sys(SYS_exit_group, 127, 0, 0, 0, 0, 0);
}
