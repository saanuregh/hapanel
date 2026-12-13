LVGL_VER := 9.6.0
VERSION ?= 0.1.0
MODE ?= kiosk
ARCH ?= $(shell dpkg --print-architecture 2>/dev/null || go env GOARCH)
BUILD := build/$(MODE)

PURE_PKGS := ./internal/config ./internal/sys ./internal/graph ./internal/icons ./internal/art ./internal/look ./internal/dashboard ./internal/ha ./internal/view

ifeq ($(MODE),desktop)
LVGL_EXTRA_LIBS := -lfreetype -lstdc++ -lm -lSDL2
LVGL_CFLAGS := $(shell pkg-config --cflags freetype2 sdl2 2>/dev/null)
else ifeq ($(MODE),kiosk)
LVGL_EXTRA_LIBS := -lfreetype -lstdc++ -lm -ldrm -linput -ludev
LVGL_CFLAGS := $(shell pkg-config --cflags freetype2 libdrm 2>/dev/null)
else ifeq ($(MODE),kiosk-egl)
LVGL_EXTRA_LIBS := -lfreetype -lstdc++ -lm -ldrm -linput -ludev -lgbm -ldl
LVGL_CFLAGS := $(shell pkg-config --cflags freetype2 libdrm gbm 2>/dev/null)
else
LVGL_EXTRA_LIBS := -lfreetype -lstdc++ -lm
LVGL_CFLAGS := $(shell pkg-config --cflags freetype2 2>/dev/null)
endif

.PHONY: lvgl build deb test clean

lvgl: $(BUILD)/install/lib/pkgconfig/lvgl.pc

$(BUILD)/lvgl-src:
	mkdir -p $(BUILD)
	curl -fsSL https://github.com/lvgl/lvgl/archive/refs/tags/v$(LVGL_VER).tar.gz | tar -xz -C $(BUILD)
	mv $(BUILD)/lvgl-$(LVGL_VER) $@

$(BUILD)/install/lib/pkgconfig/lvgl.pc: $(BUILD)/lvgl-src internal/ui/lv_conf.h
	printf '#define HAPANEL_USE_SDL %s\n#define HAPANEL_USE_DRM %s\n#define HAPANEL_USE_DRM_EGL %s\n' \
	  $$( [ "$(MODE)" = desktop ] && echo 1 || echo 0 ) \
	  $$( [ "$(MODE)" = kiosk ] || [ "$(MODE)" = kiosk-egl ] && echo 1 || echo 0 ) \
	  $$( [ "$(MODE)" = kiosk-egl ] && echo 1 || echo 0 ) > $(BUILD)/lv_conf.h
	cat internal/ui/lv_conf.h >> $(BUILD)/lv_conf.h
	cmake -S $(BUILD)/lvgl-src -B $(BUILD)/cmake -G Ninja \
	  -DCMAKE_INSTALL_PREFIX=$(CURDIR)/$(BUILD)/install \
	  -DCMAKE_C_FLAGS="$(LVGL_CFLAGS)" \
	  -DLV_BUILD_CONF_PATH=$(CURDIR)/$(BUILD)/lv_conf.h \
	  -DCONFIG_LV_BUILD_EXAMPLES=OFF -DCONFIG_LV_BUILD_DEMOS=OFF \
	  -DCONFIG_LV_USE_THORVG=ON -DCONFIG_LV_USE_THORVG_INTERNAL=ON -DLV_BUILD_INSTALL=ON
	cmake --build $(BUILD)/cmake
	cmake --install $(BUILD)/cmake
	printf '%s\n' \
	  'prefix=$(CURDIR)/$(BUILD)/install' \
	  'includedir=$${prefix}/include' \
	  'libdir=$${prefix}/lib' \
	  '' \
	  'Name: lvgl' \
	  'Description: Light and Versatile Graphics Library ($(MODE))' \
	  'Version: $(LVGL_VER)' \
	  'Cflags: -I$${includedir} -I$${includedir}/lvgl -DLV_CONF_INCLUDE_SIMPLE $(LVGL_CFLAGS)' \
	  'Libs: -L$${libdir} -Wl,--start-group -llvgl -llvgl_thorvg -Wl,--end-group $(LVGL_EXTRA_LIBS)' \
	  > $@

build: lvgl
	PKG_CONFIG_PATH=$(CURDIR)/$(BUILD)/install/lib/pkgconfig \
	  go build -ldflags="-s -w -X github.com/saanuregh/hapanel/internal/config.Version=$(VERSION)" -o $(BUILD)/hapanel ./cmd/hapanel

deb: build
	ARCH=$(ARCH) VERSION=$(VERSION) BIN=$(BUILD)/hapanel nfpm package --packager deb --target build/

test:
	CGO_ENABLED=0 go test $(PURE_PKGS)
	go test -race $(PURE_PKGS)

clean:
	rm -rf build
