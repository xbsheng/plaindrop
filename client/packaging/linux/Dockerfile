FROM golang:1.26-bookworm
RUN apt-get update && apt-get install -y --no-install-recommends \
    libgtk-3-dev libayatana-appindicator3-dev libxfixes-dev libxres-dev \
    libxml2-dev xvfb xauth dbus-x11 xclip python3 python3-dbus python3-gi \
    librsvg2-common shared-mime-info weston \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
