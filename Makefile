LVGL_VER := 9.6.0
MODE ?= kiosk
BUILD := build/$(MODE)

.PHONY: lvgl build test clean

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
	  -DLV_BUILD_CONF_PATH=$(CURDIR)/$(BUILD)/lv_conf.h \
	  -DCONFIG_LV_BUILD_EXAMPLES=OFF -DCONFIG_LV_BUILD_DEMOS=OFF \
	  -DCONFIG_LV_USE_THORVG=ON -DCONFIG_LV_USE_THORVG_INTERNAL=ON -DLV_BUILD_INSTALL=ON
	cmake --build $(BUILD)/cmake
	cmake --install $(BUILD)/cmake

build: lvgl
	PKG_CONFIG_PATH=$(CURDIR)/$(BUILD)/install/lib/pkgconfig \
	  go build -ldflags="-s -w" -o $(BUILD)/hapanel ./cmd/hapanel

test:
	CGO_ENABLED=0 go test -race ./internal/config ./internal/graph ./internal/icons ./internal/art ./internal/look ./internal/dashboard ./internal/ha ./internal/sys ./internal/view

clean:
	rm -rf build
