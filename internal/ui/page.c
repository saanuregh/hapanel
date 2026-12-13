#include "ui_internal.h"

#include <ctype.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
    ui_card_kind_t kind;
    int32_t card;
    float span;
    lv_obj_t *widget;
} cell_slot_t;

typedef struct {
    lv_obj_t *root;
    cell_slot_t *cells;
    int cell_count;
} row_slot_t;

typedef struct {
    lv_obj_t *root;
    lv_obj_t *title_lbl;
    lv_obj_t *sub_lbl;
    bool has_title;
    bool large_title;
    row_slot_t *rows;
    int row_count;
} section_slot_t;

struct ui_page_slot {
    char *title;
    bool moving;
    bool built;
    lv_obj_t *container;
    lv_obj_t *content;
    lv_obj_t *msg_box;
    lv_obj_t *msg_lbl;
    lv_obj_t *empty_lbl;
    section_slot_t *sections;
    int section_count;
};

static void format_upper(char *dst, size_t cap, const char *src) {
    size_t i = 0;
    for (; src && src[i] && i + 1 < cap; i++) {
        dst[i] = (char)toupper((unsigned char)src[i]);
    }
    dst[i] = '\0';
}

static void free_sections(ui_page_slot_t *slot) {
    if (!slot) {
        return;
    }
    for (int s = 0; s < slot->section_count; s++) {
        for (int r = 0; r < slot->sections[s].row_count; r++) {
            free(slot->sections[s].rows[r].cells);
        }
        free(slot->sections[s].rows);
    }
    free(slot->sections);
    slot->sections = NULL;
    slot->section_count = 0;
    slot->msg_box = NULL;
    slot->msg_lbl = NULL;
    slot->empty_lbl = NULL;
    slot->built = false;
}

static lv_obj_t *create_card_widget(lv_obj_t *parent, int page, int section,
                                    int32_t width, const ui_card_t *c) {
    switch (c->kind) {
    case UI_CARD_TILE:         return ui_card_tile_create(parent, page, section, c->card, width, &c->tile);
    case UI_CARD_GROUP:        return ui_card_group_create(parent, page, section, c->card, width, &c->group);
    case UI_CARD_WEATHER:      return ui_card_weather_create(parent, page, section, c->card, width, &c->weather);
    case UI_CARD_DISTRIBUTION: return ui_card_dist_create(parent, page, section, c->card, width, &c->dist);
    case UI_CARD_CLOCK:        return ui_card_clock_create(parent, page, section, c->card, width, &c->clock);
    case UI_CARD_MEDIA:        return ui_card_media_create(parent, page, section, c->card, width, &c->media);
    case UI_CARD_CALENDAR:     return ui_card_calendar_create(parent, page, section, c->card, width, &c->calendar);
    case UI_CARD_TODO:         return ui_card_todo_create(parent, page, section, c->card, width, &c->todo);
    }
    return ui_make_card(parent, width, ui_S(ui_scale(), 48.0f));
}

static void update_card_widget(lv_obj_t *obj, const ui_card_t *c) {
    if (!obj || !c) {
        return;
    }
    switch (c->kind) {
    case UI_CARD_TILE:         ui_card_tile_update(obj, &c->tile); break;
    case UI_CARD_GROUP:        ui_card_group_update(obj, &c->group); break;
    case UI_CARD_WEATHER:      ui_card_weather_update(obj, &c->weather); break;
    case UI_CARD_DISTRIBUTION: ui_card_dist_update(obj, &c->dist); break;
    case UI_CARD_CLOCK:        ui_card_clock_update(obj, &c->clock); break;
    case UI_CARD_MEDIA:        ui_card_media_update(obj, &c->media); break;
    case UI_CARD_CALENDAR:     ui_card_calendar_update(obj, &c->calendar); break;
    case UI_CARD_TODO:         ui_card_todo_update(obj, &c->todo); break;
    }
}

static bool shape_matches(const ui_page_slot_t *slot, const ui_page_t *p) {
    if (!slot->built || slot->section_count != p->section_count) {
        return false;
    }
    for (int s = 0; s < p->section_count; s++) {
        const section_slot_t *ss = &slot->sections[s];
        const ui_section_t *ps = &p->sections[s];
        bool has_title = (ps->title && ps->title[0] != '\0');
        if (ss->has_title != has_title || ss->large_title != ps->large_title ||
            ss->row_count != ps->row_count) {
            return false;
        }
        for (int r = 0; r < ps->row_count; r++) {
            const row_slot_t *rs = &ss->rows[r];
            const ui_row_t *pr = &ps->rows[r];
            if (rs->cell_count != pr->cell_count) {
                return false;
            }
            for (int c = 0; c < pr->cell_count; c++) {
                if (rs->cells[c].kind != pr->cells[c].kind ||
                    rs->cells[c].card != pr->cells[c].card ||
                    fabsf(rs->cells[c].span - pr->cells[c].span) > 0.01f) {
                    return false;
                }
            }
        }
    }
    return true;
}

ui_page_slot_t *ui_page_slot_create(lv_obj_t *pager, int32_t width, int32_t pager_h,
                                    const char *title, bool moving) {
    ui_page_slot_t *slot = (ui_page_slot_t *)calloc(1, sizeof(*slot));
    if (!slot) {
        return NULL;
    }
    float sc = ui_scale();
    int32_t margin = ui_S(sc, UI_MARGIN_LOGICAL);
    slot->title = strdup(ui_str(title));
    slot->moving = moving;

    slot->container = lv_obj_create(pager);
    lv_obj_remove_style_all(slot->container);
    lv_obj_set_size(slot->container, width, pager_h);
    lv_obj_set_scroll_dir(slot->container, LV_DIR_VER);
    lv_obj_set_scrollbar_mode(slot->container, LV_SCROLLBAR_MODE_OFF);
    lv_obj_set_scroll_chain_hor(slot->container, true);

    slot->content = lv_obj_create(slot->container);
    lv_obj_remove_style_all(slot->content);
    lv_obj_set_size(slot->content, width, LV_SIZE_CONTENT);
    lv_obj_set_style_pad_all(slot->content, margin, 0);
    lv_obj_set_style_pad_row(slot->content, ui_S(sc, 6.0f), 0);
    lv_obj_set_layout(slot->content, LV_LAYOUT_FLEX);
    lv_obj_set_flex_flow(slot->content, LV_FLEX_FLOW_COLUMN);
    lv_obj_set_scrollable(slot->content, false);
    return slot;
}

void ui_page_slot_destroy(ui_page_slot_t *slot) {
    if (!slot) {
        return;
    }
    free_sections(slot);
    free(slot->title);
    free(slot);
}

void ui_page_slot_apply_status(ui_page_slot_t *slot, const char *status, const char *message) {
    if (!slot || !slot->built) {
        return;
    }
    bool has_msg = message && message[0] != '\0';
    bool has_status = status && status[0] != '\0';
    if (slot->msg_box) {
        lv_obj_set_hidden(slot->msg_box, !has_msg);
        if (has_msg) {
            ui_set_label_text(slot->msg_lbl, message);
        }
    }
    if (slot->empty_lbl) {
        lv_obj_set_hidden(slot->empty_lbl, !(slot->section_count == 0 && !has_msg));
    }
    if (slot->content) {
        lv_obj_set_style_opa(slot->content, has_status ? 140 : LV_OPA_COVER, 0);
    }
}

static void rebuild_slot(ui_page_slot_t *slot, int page_idx, int32_t width,
                         const ui_page_t *p, const char *status, const char *message) {
    float sc = ui_scale();
    const ui_fonts_t *f = ui_fonts();
    int32_t margin = ui_S(sc, UI_MARGIN_LOGICAL);
    int32_t gap = ui_S(sc, UI_GAP_LOGICAL);
    int32_t row_w = width - 2 * margin;
    float unit = (float)(row_w - 11 * gap) / 12.0f;

    free_sections(slot);
    lv_obj_clean(slot->content);

    slot->msg_box = ui_make_card(slot->content, row_w, LV_SIZE_CONTENT);
    lv_obj_set_style_pad_all(slot->msg_box, ui_S(sc, 14.0f), 0);
    slot->msg_lbl = ui_make_label(slot->msg_box, ui_str(message), f->label, UI_COL_MUTED);
    lv_obj_set_width(slot->msg_lbl, row_w - ui_S(sc, 28.0f));
    lv_label_set_long_mode(slot->msg_lbl, LV_LABEL_LONG_MODE_WRAP);

    slot->empty_lbl = ui_make_label(slot->content, "Nothing on this page can be shown here.",
                                    f->label, UI_COL_MUTED);
    lv_obj_set_width(slot->empty_lbl, row_w);
    lv_label_set_long_mode(slot->empty_lbl, LV_LABEL_LONG_MODE_WRAP);

    if (p->section_count > 0) {
        slot->sections = (section_slot_t *)calloc((size_t)p->section_count, sizeof(section_slot_t));
        slot->section_count = p->section_count;
    }

    for (int s = 0; s < p->section_count; s++) {
        const ui_section_t *ps = &p->sections[s];
        section_slot_t *ss = &slot->sections[s];
        ss->root = lv_obj_create(slot->content);
        lv_obj_remove_style_all(ss->root);
        lv_obj_set_size(ss->root, row_w, LV_SIZE_CONTENT);
        lv_obj_set_layout(ss->root, LV_LAYOUT_FLEX);
        lv_obj_set_flex_flow(ss->root, LV_FLEX_FLOW_COLUMN);
        lv_obj_set_style_pad_row(ss->root, gap, 0);
        lv_obj_set_scrollable(ss->root, false);

        ss->has_title = (ps->title && ps->title[0] != '\0');
        ss->large_title = ps->large_title;
        if (ss->has_title) {
            lv_obj_t *hdr = lv_obj_create(ss->root);
            lv_obj_remove_style_all(hdr);
            lv_obj_set_size(hdr, row_w, ui_S(sc, ps->large_title ? 34.0f : 26.0f));
            lv_obj_set_style_pad_hor(hdr, ui_S(sc, 4.0f), 0);
            lv_obj_set_style_pad_top(hdr, ui_S(sc, ps->large_title ? 6.0f : 4.0f), 0);
            lv_obj_set_layout(hdr, LV_LAYOUT_FLEX);
            lv_obj_set_flex_flow(hdr, LV_FLEX_FLOW_ROW);
            lv_obj_set_flex_align(hdr, LV_FLEX_ALIGN_SPACE_BETWEEN, LV_FLEX_ALIGN_CENTER, LV_FLEX_ALIGN_CENTER);
            lv_obj_set_scrollable(hdr, false);

            char upper[128];
            const char *title_txt = ps->title;
            if (!ps->large_title) {
                format_upper(upper, sizeof(upper), ps->title);
                title_txt = upper;
            }
            ss->title_lbl = ui_make_label(hdr, title_txt,
                                          ps->large_title ? f->heading_b : f->caption_sb,
                                          ps->large_title ? UI_COL_TEXT : UI_COL_MUTED);
            if (!ps->large_title) {
                lv_obj_set_style_text_letter_space(ss->title_lbl, ui_S(sc, 0.8f), 0);
            }
            ss->sub_lbl = ui_make_label(hdr, ui_str(ps->subtitle),
                                        ps->large_title ? f->body_sb : f->caption,
                                        ps->large_title ? UI_COL_TEXT : UI_COL_MUTED);
        }

        if (ps->row_count > 0) {
            ss->rows = (row_slot_t *)calloc((size_t)ps->row_count, sizeof(row_slot_t));
            ss->row_count = ps->row_count;
        }
        for (int r = 0; r < ps->row_count; r++) {
            const ui_row_t *pr = &ps->rows[r];
            row_slot_t *rs = &ss->rows[r];
            rs->root = lv_obj_create(ss->root);
            lv_obj_remove_style_all(rs->root);
            lv_obj_set_size(rs->root, row_w, LV_SIZE_CONTENT);
            lv_obj_set_layout(rs->root, LV_LAYOUT_FLEX);
            lv_obj_set_flex_flow(rs->root, LV_FLEX_FLOW_ROW);
            lv_obj_set_flex_align(rs->root, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START, LV_FLEX_ALIGN_START);
            lv_obj_set_style_pad_column(rs->root, gap, 0);
            lv_obj_set_scrollable(rs->root, false);

            if (pr->cell_count > 0) {
                rs->cells = (cell_slot_t *)calloc((size_t)pr->cell_count, sizeof(cell_slot_t));
                rs->cell_count = pr->cell_count;
            }
            for (int c = 0; c < pr->cell_count; c++) {
                const ui_card_t *pc = &pr->cells[c];
                float wf = pc->span * unit + (pc->span - 1.0f) * (float)gap;
                int32_t cw = wf > 0.0f ? (int32_t)lroundf(wf) : 0;
                rs->cells[c].kind = pc->kind;
                rs->cells[c].card = pc->card;
                rs->cells[c].span = pc->span;
                rs->cells[c].widget = create_card_widget(rs->root, page_idx, s, cw, pc);
            }
        }
    }

    slot->built = true;
    ui_page_slot_apply_status(slot, status, message);
}

void ui_page_slot_update(ui_page_slot_t *slot, int page_idx, int32_t width,
                         const ui_page_t *p, const char *status, const char *message) {
    if (!slot || !p) {
        return;
    }
    if (p->title && (!slot->title || strcmp(slot->title, p->title) != 0)) {
        free(slot->title);
        slot->title = strdup(p->title);
    }
    slot->moving = p->moving;

    if (shape_matches(slot, p)) {
        for (int s = 0; s < p->section_count; s++) {
            const ui_section_t *ps = &p->sections[s];
            section_slot_t *ss = &slot->sections[s];
            if (ss->has_title) {
                if (ps->large_title) {
                    ui_set_label_text(ss->title_lbl, ps->title);
                } else {
                    char upper[128];
                    format_upper(upper, sizeof(upper), ps->title);
                    ui_set_label_text(ss->title_lbl, upper);
                }
                ui_set_label_text(ss->sub_lbl, ps->subtitle);
            }
            for (int r = 0; r < ps->row_count; r++) {
                for (int c = 0; c < ps->rows[r].cell_count; c++) {
                    update_card_widget(ss->rows[r].cells[c].widget, &ps->rows[r].cells[c]);
                }
            }
        }
        ui_page_slot_apply_status(slot, status, message);
    } else {
        rebuild_slot(slot, page_idx, width, p, status, message);
    }
}

void ui_page_slot_evict(ui_page_slot_t *slot) {
    if (!slot) {
        return;
    }
    free_sections(slot);
    if (slot->content) {
        lv_obj_clean(slot->content);
    }
}

const char *ui_page_slot_title(const ui_page_slot_t *slot) {
    return (slot && slot->title) ? slot->title : "";
}

bool ui_page_slot_moving(const ui_page_slot_t *slot) {
    return slot ? slot->moving : false;
}

void ui_page_slot_set_moving(ui_page_slot_t *slot, bool moving) {
    if (slot) {
        slot->moving = moving;
    }
}
