#include <lvgl/lvgl.h>
#include "ui.h"

#if LV_USE_LINUX_DRM
const char *hapanel_ui_backend_name(void) {
#if LV_USE_OPENGLES
    return "drm-egl";
#else
    return "drm-software";
#endif
}

int hapanel_ui_init_stub(void) {
    lv_init();
    lv_freetype_init(512);
    return 0;
}
#endif
