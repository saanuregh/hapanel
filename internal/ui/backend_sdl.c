#include <lvgl/lvgl.h>
#include "ui.h"

#if LV_USE_SDL
const char *hapanel_ui_backend_name(void) {
    return "sdl2";
}

int hapanel_ui_init_stub(void) {
    lv_init();
    lv_freetype_init(512);
    return 0;
}
#endif
