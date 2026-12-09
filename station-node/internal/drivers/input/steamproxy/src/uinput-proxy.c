/* Session uinput for Steam Input.
 *
 * A CUSE device /dev/pcuinput-<session>. Each open is its own /dev/uinput fd on the host.
 * UI_DEV_CREATE is preceded by UI_SET_PHYS of "pixelcloud/<session>", so udev can keep the
 * device off seat0. The client's phys, name and ids are not rewritten otherwise.
 *
 * Rebuild (the ELF in the parent directory is embedded in the station binary):
 *   station-node/internal/uinputproxy/src/build.sh
 * The station does not compile this; libfuse3 is needed where the proxy runs.
 */
#define _GNU_SOURCE
#define FUSE_USE_VERSION 31

#include <cuse_lowlevel.h>
#include <errno.h>
#include <fcntl.h>
#include <linux/uinput.h>
#include <poll.h>
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/eventfd.h>
#include <sys/ioctl.h>
#include <unistd.h>

#define PHYS_MAX 96
#define IOCTL_MAX 4096
#define COPY_MAX (1 << 20)

static char session_id[65];
static char phys[PHYS_MAX];
/* DEVNAME=pcuinput- plus a 64-character session id, and the terminator. */
static char dev_info[96];

struct conn {
	int ufd;
	int wake;
	int stop;
	int started;
	pthread_t thr;
	pthread_mutex_t mu;
	struct fuse_pollhandle *ph;
};

static int valid_id(const char *id)
{
	size_t n;

	if (!id)
		return 0;
	n = strlen(id);
	if (n < 1 || n > 64)
		return 0;
	for (; *id; id++) {
		char c = *id;
		if (!((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
		      (c >= '0' && c <= '9') || c == '_' || c == '-'))
			return 0;
	}
	return 1;
}

static struct conn *conn_of(struct fuse_file_info *fi)
{
	if (!fi || fi->fh == 0)
		return NULL;
	return (struct conn *)(uintptr_t)fi->fh;
}

static void *watch_conn(void *arg)
{
	struct conn *c = arg;

	for (;;) {
		struct pollfd pfd[2];
		struct fuse_pollhandle *ph = NULL;
		int stop, dead, rc;

		pfd[0].fd = c->ufd;
		pfd[0].events = POLLIN;
		pfd[0].revents = 0;
		pfd[1].fd = c->wake;
		pfd[1].events = POLLIN;
		pfd[1].revents = 0;
		rc = poll(pfd, 2, -1);
		if (rc < 0) {
			if (errno == EINTR)
				continue;
			break;
		}
		dead = pfd[0].revents & (POLLERR | POLLHUP | POLLNVAL);
		pthread_mutex_lock(&c->mu);
		stop = c->stop;
		if (!stop && (pfd[0].revents & (POLLIN | POLLERR | POLLHUP | POLLNVAL))) {
			ph = c->ph;
			c->ph = NULL;
		}
		pthread_mutex_unlock(&c->mu);
		if (ph) {
			fuse_lowlevel_notify_poll(ph);
			fuse_pollhandle_destroy(ph);
		}
		if (stop || (pfd[1].revents & POLLIN) || dead)
			break;
	}
	return NULL;
}

static void proxy_open(fuse_req_t req, struct fuse_file_info *fi)
{
	struct conn *c;
	int flags, fd;

	c = calloc(1, sizeof(*c));
	if (!c) {
		fuse_reply_err(req, ENOMEM);
		return;
	}
	c->ufd = -1;
	c->wake = -1;
	flags = O_RDWR | O_CLOEXEC;
	if (fi->flags & O_NONBLOCK)
		flags |= O_NONBLOCK;
	fd = open("/dev/uinput", flags);
	if (fd < 0) {
		int err = errno;
		free(c);
		fuse_reply_err(req, err);
		return;
	}
	c->ufd = fd;
	c->wake = eventfd(0, EFD_CLOEXEC | EFD_NONBLOCK);
	if (c->wake < 0 || pthread_mutex_init(&c->mu, NULL) != 0) {
		int err = errno;
		close(fd);
		if (c->wake >= 0)
			close(c->wake);
		free(c);
		fuse_reply_err(req, err ? err : ENOMEM);
		return;
	}
	if (pthread_create(&c->thr, NULL, watch_conn, c) != 0) {
		close(fd);
		close(c->wake);
		pthread_mutex_destroy(&c->mu);
		free(c);
		fuse_reply_err(req, EAGAIN);
		return;
	}
	c->started = 1;
	fi->fh = (uint64_t)(uintptr_t)c;
	fi->direct_io = 1;
	fuse_reply_open(req, fi);
}

static void proxy_read(fuse_req_t req, size_t size, off_t off, struct fuse_file_info *fi)
{
	struct conn *c = conn_of(fi);
	char *buf;
	ssize_t n;

	(void)off;
	if (!c) {
		fuse_reply_err(req, EIO);
		return;
	}
	if (size > COPY_MAX) {
		fuse_reply_err(req, EINVAL);
		return;
	}
	buf = malloc(size ? size : 1);
	if (!buf) {
		fuse_reply_err(req, ENOMEM);
		return;
	}
	do {
		n = read(c->ufd, buf, size);
	} while (n < 0 && errno == EINTR);
	if (n < 0) {
		int err = errno;
		free(buf);
		fuse_reply_err(req, err);
		return;
	}
	fuse_reply_buf(req, buf, (size_t)n);
	free(buf);
}

static void proxy_write(fuse_req_t req, const char *buf, size_t size, off_t off,
			struct fuse_file_info *fi)
{
	struct conn *c = conn_of(fi);
	ssize_t n;

	(void)off;
	if (!c) {
		fuse_reply_err(req, EIO);
		return;
	}
	if (size > COPY_MAX) {
		fuse_reply_err(req, EINVAL);
		return;
	}
	do {
		n = write(c->ufd, buf, size);
	} while (n < 0 && errno == EINTR);
	if (n < 0) {
		fuse_reply_err(req, errno);
		return;
	}
	fuse_reply_write(req, (size_t)n);
}

static void reply_ioctl_err(fuse_req_t req, int err)
{
	fuse_reply_err(req, err);
}

/* True when the kernel takes the bit index as the ioctl argument, not a userspace buffer. */
static int bit_number_ioctl(int cmd)
{
	switch (cmd) {
	case UI_SET_EVBIT:
	case UI_SET_KEYBIT:
	case UI_SET_RELBIT:
	case UI_SET_ABSBIT:
	case UI_SET_MSCBIT:
	case UI_SET_LEDBIT:
	case UI_SET_SNDBIT:
	case UI_SET_FFBIT:
	case UI_SET_SWBIT:
	case UI_SET_PROPBIT:
		return 1;
	default:
		return 0;
	}
}

static void forward_ioctl(fuse_req_t req, int fd, unsigned long cmd, void *arg,
			  const void *in_buf, size_t in_bufsz, size_t out_bufsz)
{
	size_t in_want = 0, out_want = 0, n;
	unsigned dir = _IOC_DIR(cmd);
	unsigned char buf[IOCTL_MAX];
	int rc;

	if (dir & _IOC_WRITE)
		in_want = _IOC_SIZE(cmd);
	if (dir & _IOC_READ)
		out_want = _IOC_SIZE(cmd);
	if (in_want > IOCTL_MAX || out_want > IOCTL_MAX) {
		reply_ioctl_err(req, EINVAL);
		return;
	}
	if (in_bufsz < in_want || out_bufsz < out_want) {
		struct iovec in_iov, out_iov;
		in_iov.iov_base = arg;
		in_iov.iov_len = in_want;
		out_iov.iov_base = arg;
		out_iov.iov_len = out_want;
		fuse_reply_ioctl_retry(req,
				       in_want ? &in_iov : NULL, in_want ? 1 : 0,
				       out_want ? &out_iov : NULL, out_want ? 1 : 0);
		return;
	}
	n = out_want > in_want ? out_want : in_want;
	if (n)
		memset(buf, 0, n);
	if (in_want)
		memcpy(buf, in_buf, in_want);
	rc = n ? ioctl(fd, cmd, buf) : ioctl(fd, cmd);
	if (rc < 0) {
		reply_ioctl_err(req, errno);
		return;
	}
	fuse_reply_ioctl(req, 0, out_want ? buf : NULL, out_want);
}

static void proxy_ioctl(fuse_req_t req, int cmd, void *arg, struct fuse_file_info *fi,
			unsigned flags, const void *in_buf, size_t in_bufsz, size_t out_bufsz)
{
	struct conn *c = conn_of(fi);

	if (!c) {
		reply_ioctl_err(req, EIO);
		return;
	}
	if (flags & FUSE_IOCTL_COMPAT) {
		reply_ioctl_err(req, ENOTTY);
		return;
	}
	/* Only uinput's own ioctls reach the host's /dev/uinput. */
	if (_IOC_TYPE((unsigned int)cmd) != UINPUT_IOCTL_BASE) {
		reply_ioctl_err(req, ENOTTY);
		return;
	}
	/* The client's string is ignored. Phys is forced at create, which is the last write. */
	if (cmd == UI_SET_PHYS) {
		fuse_reply_ioctl(req, 0, NULL, 0);
		return;
	}
	/*
	 * UI_SET_EVBIT and the other bit ioctls encode sizeof(int) but the kernel reads the
	 * bit number from the argument, not from a buffer. Copying that number as a pointer
	 * makes ABS_X (0) fault and the axis setup fail, so Steam never creates its device.
	 */
	if (bit_number_ioctl(cmd)) {
		if (ioctl(c->ufd, (unsigned int)cmd, (unsigned long)arg) < 0) {
			reply_ioctl_err(req, errno);
			return;
		}
		fuse_reply_ioctl(req, 0, NULL, 0);
		return;
	}
	if (cmd == UI_DEV_CREATE) {
		if (ioctl(c->ufd, UI_SET_PHYS, phys) < 0) {
			reply_ioctl_err(req, errno);
			return;
		}
		if (ioctl(c->ufd, UI_DEV_CREATE) < 0) {
			reply_ioctl_err(req, errno);
			return;
		}
		fuse_reply_ioctl(req, 0, NULL, 0);
		return;
	}
	forward_ioctl(req, c->ufd, (unsigned long)cmd, arg, in_buf, in_bufsz, out_bufsz);
}

static void proxy_poll(fuse_req_t req, struct fuse_file_info *fi, struct fuse_pollhandle *ph)
{
	struct conn *c = conn_of(fi);
	struct pollfd pfd;
	int rc;

	if (!c) {
		if (ph)
			fuse_pollhandle_destroy(ph);
		fuse_reply_err(req, EIO);
		return;
	}
	pfd.fd = c->ufd;
	pfd.events = POLLIN | POLLOUT;
	pfd.revents = 0;
	rc = poll(&pfd, 1, 0);
	if (rc < 0) {
		int err = errno;
		if (ph)
			fuse_pollhandle_destroy(ph);
		fuse_reply_err(req, err);
		return;
	}
	if (ph) {
		if (pfd.revents & (POLLIN | POLLERR | POLLHUP | POLLNVAL)) {
			fuse_pollhandle_destroy(ph);
		} else {
			pthread_mutex_lock(&c->mu);
			if (c->ph)
				fuse_pollhandle_destroy(c->ph);
			c->ph = c->stop ? NULL : ph;
			if (c->stop)
				fuse_pollhandle_destroy(ph);
			pthread_mutex_unlock(&c->mu);
		}
	}
	fuse_reply_poll(req, (unsigned)pfd.revents);
}

static void proxy_release(fuse_req_t req, struct fuse_file_info *fi)
{
	struct conn *c = conn_of(fi);
	struct fuse_pollhandle *ph = NULL;
	uint64_t one = 1;

	if (!c) {
		fuse_reply_err(req, EIO);
		return;
	}
	pthread_mutex_lock(&c->mu);
	c->stop = 1;
	ph = c->ph;
	c->ph = NULL;
	pthread_mutex_unlock(&c->mu);
	if (ph)
		fuse_pollhandle_destroy(ph);
	if (c->wake >= 0)
		(void)write(c->wake, &one, sizeof one);
	if (c->started)
		pthread_join(c->thr, NULL);
	if (c->ufd >= 0)
		close(c->ufd);
	if (c->wake >= 0)
		close(c->wake);
	pthread_mutex_destroy(&c->mu);
	free(c);
	fi->fh = 0;
	fuse_reply_err(req, 0);
}

static void proxy_flush(fuse_req_t req, struct fuse_file_info *fi)
{
	(void)fi;
	fuse_reply_err(req, 0);
}

static const struct cuse_lowlevel_ops proxy_ops = {
	.open = proxy_open,
	.read = proxy_read,
	.write = proxy_write,
	.flush = proxy_flush,
	.release = proxy_release,
	.ioctl = proxy_ioctl,
	.poll = proxy_poll,
};

int main(int argc, char **argv)
{
	const char *info[1];
	struct cuse_info ci;
	char *fuse_argv[3];
	int n;

	if (argc != 2 || !valid_id(argv[1])) {
		fprintf(stderr, "usage: uinput-proxy <session-id>\n");
		return 2;
	}
	memcpy(session_id, argv[1], strlen(argv[1]) + 1);
	n = snprintf(phys, sizeof phys, "pixelcloud/%s", session_id);
	if (n < 0 || (size_t)n >= sizeof phys)
		return 2;
	n = snprintf(dev_info, sizeof dev_info, "DEVNAME=pcuinput-%s", session_id);
	if (n < 0 || (size_t)n >= sizeof dev_info)
		return 2;
	info[0] = dev_info;
	memset(&ci, 0, sizeof ci);
	ci.flags = CUSE_UNRESTRICTED_IOCTL;
	ci.dev_info_argc = 1;
	ci.dev_info_argv = info;
	/* -f: stay in the foreground. A daemonized proxy would leave the station's supervision. */
	fuse_argv[0] = argv[0];
	fuse_argv[1] = "-f";
	fuse_argv[2] = NULL;
	return cuse_lowlevel_main(2, fuse_argv, &ci, &proxy_ops, NULL);
}
