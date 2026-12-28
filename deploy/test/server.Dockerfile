# An empty Ubuntu 24.04 with systemd and SSH, as a hosting company hands it over:
# the machine on which the rehearsal runs server-setup.sh and everything after it.
# It is a container of its own with its own Docker, so a rehearsal touches nothing
# of the machine it runs on. nghttp2-client is not the hosting company's: with it
# the rehearsal leaves in the middle of a response.
FROM ubuntu:24.04

RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        systemd systemd-sysv dbus openssh-server sudo ca-certificates curl git iproute2 kmod nghttp2-client \
    && rm -rf /var/lib/apt/lists/*

# In a container these would change the machine outside: kernel settings, modules, devices.
RUN systemctl mask systemd-sysctl.service systemd-modules-load.service systemd-udevd.service \
        systemd-udev-trigger.service systemd-binfmt.service proc-sys-fs-binfmt_misc.automount \
        sys-kernel-debug.mount sys-kernel-tracing.mount sys-kernel-config.mount sys-fs-fuse-connections.mount \
        systemd-firstboot.service systemd-resolved.service getty.target console-getty.service \
    && systemctl enable ssh.service

STOPSIGNAL SIGRTMIN+3
CMD ["/sbin/init"]
