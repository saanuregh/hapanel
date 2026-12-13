#include <lvgl/lvgl.h>
#include "ui.h"

#if !LV_USE_LINUX_DRM && !LV_USE_SDL
const char *hapanel_ui_backend_name(void) {
    return "headless";
}

int hapanel_ui_init_stub(void) {
    lv_init();
    lv_freetype_init(512);
    return 0;
}
#endif
