#include "ui_internal.h"

lv_obj_t *ui_stats_page_create(lv_obj_t *parent, int32_t width) {
    lv_obj_t *obj = lv_obj_create(parent);
    lv_obj_remove_style_all(obj);
    lv_obj_set_size(obj, width, LV_SIZE_CONTENT);
    ui_set_scrollable(obj, false);
    lv_obj_t *lbl = ui_make_label(obj, "Panel stats", ui_fonts()->heading_b, UI_COL_TEXT);
    lv_obj_set_pos(lbl, ui_S(ui_scale(), UI_MARGIN_LOGICAL), ui_S(ui_scale(), UI_MARGIN_LOGICAL));
    return obj;
}

void ui_stats_page_update(lv_obj_t *obj, const ui_stat_tile_t *tiles, int count) {
    (void)obj; (void)tiles; (void)count;
}
