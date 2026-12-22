# Game session images: one container per play session, one image per mode.
# Runs the game inside headless gamescope and streams its picture and sound as RTP.
#
#   docker build --target circle -t pixel-cloud/session:circle-dev station-node/docker/session
#   docker build --target steam  -t pixel-cloud/session:steam-dev  station-node/docker/session
#   docker build --target demo   -t pixel-cloud/session:demo-dev   station-node/docker/session
#
# circle and steam build on the same base, so a station keeps its layers when the mode changes or
# the scripts do. demo is a stage of its own, without the GPU stack: a CPU-only showcase station
# needs none of it, and the home stations' image does not carry the software encoder. Every stage
# is pinned: Fedora by digest and only the repositories of its
# release, never their updates, so that a rebuild makes the same layers; a newer base is a new
# FEDORA_IMAGE and FEDORA_RELEASE.

ARG FEDORA_IMAGE=quay.io/fedora/fedora-minimal@sha256:f5526a8368d7466cc0f5a76260dc9d09ade9859c3b7c5aa9c535b984d7fc3d1f

# vah265enc and vaav1enc that change their bitrate without a key frame
# (patches/gst-va-*-live-bitrate.patch), h265's min-qp with it (gst-va-h265-live-min-qp.patch) AV1's long GOP (gst-va-av1-gop.patch) and frame rate (gst-va-av1-live-framerate.patch):
# the VA plugin of the very gst-plugins-bad the base installs from the pinned release,
# rebuilt with the patches.
FROM ${FEDORA_IMAGE} AS va-plugin
ARG GST_VERSION=1.28.7
# SHA-256 of gst-plugins-bad-${GST_VERSION}.tar.xz from gstreamer.freedesktop.org.
ARG GST_BAD_SHA256=dc525383c18b2c265bbe6a43d498656cd918aaa130aa4e3abeabcdaa741c3ffe
COPY patches/gst-va-h265-live-bitrate.patch patches/gst-va-h265-live-min-qp.patch patches/gst-va-av1-live-bitrate.patch patches/gst-va-av1-gop.patch patches/gst-va-av1-live-framerate.patch /tmp/
RUN echo "**** Build the VA plugin of gst-plugins-bad ${GST_VERSION} with the live bitrate ****" \
    && dnf5 -y --setopt=install_weak_deps=False --repo=fedora install \
        meson ninja-build gcc gcc-c++ patch tar xz curl \
        gstreamer1-devel gstreamer1-plugins-base-devel gstreamer1-plugins-bad-free-devel libva-devel libdrm-devel \
    && test "$(rpm -q --qf '%{VERSION}' gstreamer1-plugins-bad-free)" = "${GST_VERSION}" \
    && curl -fL -o /tmp/bad.tar.xz \
        "https://gstreamer.freedesktop.org/src/gst-plugins-bad/gst-plugins-bad-${GST_VERSION}.tar.xz" \
    && echo "${GST_BAD_SHA256}  /tmp/bad.tar.xz" | sha256sum -c - \
    && tar -xJf /tmp/bad.tar.xz -C /tmp \
    && cd "/tmp/gst-plugins-bad-${GST_VERSION}" \
    && patch -p1 < /tmp/gst-va-h265-live-bitrate.patch \
    && patch -p1 < /tmp/gst-va-h265-live-min-qp.patch \
    && patch -p1 < /tmp/gst-va-av1-live-bitrate.patch \
    && patch -p1 < /tmp/gst-va-av1-gop.patch \
    && patch -p1 < /tmp/gst-va-av1-live-framerate.patch \
    && meson setup build -Dauto_features=disabled -Dva=enabled -Dgpl=enabled >/dev/null \
    && ninja -C build sys/va/libgstva.so >/dev/null \
    && install -D build/sys/va/libgstva.so /out/libgstva.so

# rtpav1pay for the TV app's AV1: Fedora packages no gst-plugins-rs, so its RTP plugin
# is built from the tag of the same GStreamer, with the crates its Cargo.lock names.
FROM ${FEDORA_IMAGE} AS rs-rtp
ARG GST_VERSION=1.28.7
# SHA-256 of gst-plugins-rs-gstreamer-${GST_VERSION}.tar.gz from gitlab.freedesktop.org.
ARG GST_RS_SHA256=68c71e71858ae4feb8f7e995d466509f0c9181ba8a42e63464a48841e75ec7b0
RUN echo "**** Build the RTP plugin of gst-plugins-rs ${GST_VERSION} ****" \
    && dnf5 -y --setopt=install_weak_deps=False --repo=fedora install \
        cargo rust gcc pkgconf-pkg-config git tar gzip curl \
        gstreamer1-devel gstreamer1-plugins-base-devel \
    && test "$(rpm -q --qf '%{VERSION}' gstreamer1-devel)" = "${GST_VERSION}" \
    && curl -fL -o /tmp/rs.tar.gz \
        "https://gitlab.freedesktop.org/gstreamer/gst-plugins-rs/-/archive/gstreamer-${GST_VERSION}/gst-plugins-rs-gstreamer-${GST_VERSION}.tar.gz" \
    && echo "${GST_RS_SHA256}  /tmp/rs.tar.gz" | sha256sum -c - \
    && tar -xzf /tmp/rs.tar.gz -C /tmp \
    && cd "/tmp/gst-plugins-rs-gstreamer-${GST_VERSION}" \
    && cargo build --release --locked -p gst-plugin-rtp \
    && install -D target/release/libgstrsrtp.so /out/libgstrsrtp.so

FROM ${FEDORA_IMAGE} AS base
ARG FEDORA_RELEASE=45
ARG GST_VERSION=1.28.7

# RPM Fusion for the VA-API driver that encodes H.264 and H.265 (Fedora's own leaves them out)
# and for steam, whose package is the bootstrapper and the 32-bit libraries Steam, Proton and
# native games need. Weak dependencies stay out.
RUN echo "**** Install the compositor, media stack and GPU drivers ****" \
    && repos="--repo=fedora --repo=rpmfusion-free --repo=rpmfusion-nonfree" \
    && dnf5 -y --setopt=install_weak_deps=False --repo=fedora install \
        "https://mirrors.rpmfusion.org/free/fedora/rpmfusion-free-release-${FEDORA_RELEASE}.noarch.rpm" \
        "https://mirrors.rpmfusion.org/nonfree/fedora/rpmfusion-nonfree-release-${FEDORA_RELEASE}.noarch.rpm" \
    && dnf5 -y --setopt=install_weak_deps=False $repos install \
        gamescope xorg-x11-server-Xwayland \
        pipewire wireplumber pipewire-pulseaudio pulseaudio-utils pipewire-utils \
        gstreamer1 gstreamer1-plugins-base gstreamer1-plugins-good gstreamer1-plugins-bad-free \
        pipewire-gstreamer \
        mesa-dri-drivers.x86_64 mesa-vulkan-drivers.x86_64 mesa-va-drivers-freeworld.x86_64 vulkan-loader.x86_64 \
        mesa-dri-drivers.i686 mesa-vulkan-drivers.i686 vulkan-loader.i686 \
        pipewire-alsa.i686 pulseaudio-libs.i686 \
        steam python3 jq dbus-daemon dbus-tools dbus-x11 dejavu-sans-fonts util-linux procps-ng \
        tar gzip xz findutils diffutils coreutils \
    && dnf5 clean all \
    && test "$(rpm -q --qf '%{VERSION}' gstreamer1-plugins-bad-free)" = "${GST_VERSION}" \
    && echo "**** gamescope without its file capability ****" \
    && python3 -c "import os; os.removexattr('/usr/bin/gamescope', 'security.capability')"

# The patched VA plugin in place of the release's own, and the RTP plugin of
# gst-plugins-rs for AV1.
COPY --from=va-plugin /out/libgstva.so /usr/lib64/gstreamer-1.0/libgstva.so
COPY --from=rs-rtp /out/libgstrsrtp.so /usr/lib64/gstreamer-1.0/libgstrsrtp.so

# Fedora gives gamescope cap_sys_nice as a file capability. A session runs with no-new-privileges, where the kernel refuses to start a file with capabilities; gamescope only uses it to
# raise its own priority.

# The circle mode: games of the station's own folders, Windows ones through this Proton
# with one prefix per player.
FROM base AS circle
ARG GE_PROTON_VERSION=GE-Proton11-12
# SHA-512 of ${GE_PROTON_VERSION}-x86_64.tar.gz, from the .sha512sum file of the release.
ARG GE_PROTON_SHA512=2e37447902529c9fc39138dc0b3f24aed3513b59a190b825e6b4a668e49e2033bdf6b8a7998e8686e067bbb3f61f3a6633e2408f0cc96f6dad983bd18e2db31e

RUN echo "**** Install ${GE_PROTON_VERSION} ****" \
    && tool="/opt/proton" \
    && mkdir -p "$tool" \
    && curl -fL -o /tmp/proton.tar.gz \
        "https://github.com/GloriousEggroll/proton-ge-custom/releases/download/${GE_PROTON_VERSION}/${GE_PROTON_VERSION}-x86_64.tar.gz" \
    && echo "${GE_PROTON_SHA512}  /tmp/proton.tar.gz" | sha512sum -c - \
    && tar -xzf /tmp/proton.tar.gz -C "$tool" --strip-components=1 \
    && rm /tmp/proton.tar.gz

ENV PROTONPATH=/opt/proton

# A whole prefix of this Proton, made once: a session fills the player's prefix from
# it, and the station leaves out of the player's copy every file still the same as here.
# Without UMU_ID Proton waits for a Steam client; with no display Wine uses no driver.
RUN echo "**** Prefix template ****" \
    && export HOME=/tmp/template-home XDG_RUNTIME_DIR=/tmp/template-xdg \
        STEAM_COMPAT_DATA_PATH=/opt/prefix-template \
        STEAM_COMPAT_CLIENT_INSTALL_PATH=/tmp/template-home/.steam \
        UMU_ID=umu-default SteamAppId=default SteamGameId=default WINEDEBUG=-all \
        WINEDLLOVERRIDES="winex11.drv,winewayland.drv=d" \
    && mkdir -p -m 700 "$XDG_RUNTIME_DIR" "$STEAM_COMPAT_CLIENT_INSTALL_PATH" "$STEAM_COMPAT_DATA_PATH" \
    && timeout 300 /opt/proton/proton run wineboot -u </dev/null \
    && WINEPREFIX=/opt/prefix-template/pfx timeout 60 /opt/proton/files/bin/wineserver -w \
    && rm -rf /tmp/template-home /tmp/template-xdg /opt/prefix-template/pfx.lock \
    && test "$(find /opt/prefix-template/pfx/drive_c/windows -type f | wc -l)" -gt 500 \
    && chmod -R a+rX /opt/prefix-template \
    && (cd /opt/prefix-template && find . -type f -print0 | sort -z | xargs -0 sha256sum) >/opt/prefix-template.sha256

COPY entrypoint.sh session.sh rtp-relay.py text-input.py mic-relay.py video-encoder.py va-encoders.sh /opt/pixel-cloud/
RUN chmod +x /opt/pixel-cloud/*

# The session runs as whatever uid the station gives it, on a read-only root. dbus
# and Wine need that uid in the user database, so the database lives in the tmpfs /tmp and
# the entrypoint adds the uid to it. This must stay the last step that touches users.
RUN cp /etc/passwd /etc/passwd.image && cp /etc/group /etc/group.image \
    && ln -sf /tmp/passwd /etc/passwd && ln -sf /tmp/group /etc/group \
    && rm -f /etc/machine-id && ln -sf /tmp/machine-id /etc/machine-id

ENTRYPOINT ["/opt/pixel-cloud/entrypoint.sh"]

# The steam mode: the player's Steam. The client is not in the image: the
# station keeps it, updated by steam-update.sh run from this image, and gives each session a
# copy at /opt/steam. Steam installs its runtimes and Proton into the station's library itself.
FROM base AS steam
RUN echo "**** Install the display of the Steam update ****" \
    && dnf5 -y --setopt=install_weak_deps=False --repo=fedora install xorg-x11-server-Xvfb xorg-x11-xauth which python3-gobject-base \
    && dnf5 clean all

COPY entrypoint.sh session.sh rtp-relay.py text-input.py mic-relay.py video-encoder.py va-encoders.sh \
    steam-launch.sh steam-config.py steam-update.sh steam-copy.sh steam-signout.py login1.py \
    networkmanager.py system-bus.conf /opt/pixel-cloud/
COPY steamos-session-select /usr/local/bin/
RUN chmod +x /opt/pixel-cloud/* /usr/local/bin/steamos-session-select

# The session runs as whatever uid the station gives it, on a read-only root. dbus
# and Wine need that uid in the user database, so the database lives in the tmpfs /tmp and
# the entrypoint adds the uid to it. This must stay the last step that touches users.
RUN cp /etc/passwd /etc/passwd.image && cp /etc/group /etc/group.image \
    && ln -sf /tmp/passwd /etc/passwd && ln -sf /tmp/group /etc/group \
    && rm -f /etc/machine-id && ln -sf /tmp/machine-id /etc/machine-id

ENTRYPOINT ["/opt/pixel-cloud/entrypoint.sh"]

# The demo mode: lightweight CPU-encoded showcase image (Xvfb + x264enc + Chocolate Doom + Freedoom)
# without 32-bit Steam/Proton runtimes or GPU driver layers.
FROM ${FEDORA_IMAGE} AS demo
ARG FEDORA_RELEASE=45

RUN echo "**** Install lightweight software display, media stack and Freedoom ****" \
    && dnf5 -y --setopt=install_weak_deps=False --repo=fedora install \
        "https://mirrors.rpmfusion.org/free/fedora/rpmfusion-free-release-${FEDORA_RELEASE}.noarch.rpm" \
    && dnf5 -y --setopt=install_weak_deps=False --repo=fedora --repo=rpmfusion-free install \
        xorg-x11-server-Xvfb libX11 libXtst libXfixes \
        pipewire wireplumber pipewire-pulseaudio pulseaudio-utils pipewire-utils \
        gstreamer1 gstreamer1-plugins-base gstreamer1-plugins-good gstreamer1-plugins-bad-free gstreamer1-plugins-ugly \
        chocolate-doom freedoom freedoom2 \
        python3 jq bash dbus-daemon dbus-tools dbus-x11 dejavu-sans-fonts util-linux procps-ng \
        tar gzip xz findutils diffutils coreutils \
    && dnf5 clean all

COPY entrypoint.sh session.sh rtp-relay.py text-input.py mic-relay.py video-encoder.py freedoom-launch.sh joystick-guid.py /opt/pixel-cloud/
RUN chmod +x /opt/pixel-cloud/*

RUN cp /etc/passwd /etc/passwd.image && cp /etc/group /etc/group.image \
    && ln -sf /tmp/passwd /etc/passwd && ln -sf /tmp/group /etc/group \
    && rm -f /etc/machine-id && ln -sf /tmp/machine-id /etc/machine-id

ENTRYPOINT ["/opt/pixel-cloud/entrypoint.sh"]
