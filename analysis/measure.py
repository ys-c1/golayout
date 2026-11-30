#!/usr/bin/env python3
"""字幕框单行容量上界与折行容量抬高的实测脚本。

模型:
  - 名义字宽: fontTools hmtx advance / unitsPerEm * 字号 (排版模型, 无渲染取整)
  - 实测字宽: PIL(FreeType) ImageFont.getlength (渲染路径, 含 hinting/kerning)
折行:
  - 空格优先贪心: 以空格为断点机会, 仅当整词放不下才回退到硬切分
  - 折行处空白 delta_i = 框宽 W - 行内最后一个字的墨水后沿(即整行渲染宽度)
所有外部路径以参数/常量显式给出, 建议以 `python3 -I` 运行。
"""
import json
import math
import os
import sys

SITE = "/home/ys/.local/lib/python3.14/site-packages"
if SITE not in sys.path:
    sys.path.insert(0, SITE)

from fontTools.ttLib import TTFont
from PIL import ImageFont

FONT_PATH = "/home/ys/.local/share/fonts/NotoSansCJKsc-Regular.ttf"
FONT_NAME = "Noto Sans CJK SC Regular"
SCREEN_W = 393.0          # 移动端逻辑屏宽 px (iPhone 口径)
BOX_FRAC = 0.6            # 框宽 = 屏宽六成
BOX_W = SCREEN_W * BOX_FRAC
SIZES = [14, 18, 22, 26]
CORPUS = "打包时字幕框 总是放不下 一句话 被切成了三行 UI字幕 单行最多几个字 得先给一个上界"
OUT = "/home/ys/feedback/uidreczz28fXZzVzKXF/artifacts/caption/measure.json"


def load_font():
    f = TTFont(FONT_PATH, lazy=True)
    upm = f["head"].unitsPerEm
    cmap = f.getBestCmap()
    hmtx = f["hmtx"]
    adv_em = {ch: hmtx[cmap[ord(ch)]][0] / upm for ch in set(CORPUS) if ch != " "}
    # 空格单独取
    space_gid = cmap[ord(" ")]
    space_em = hmtx[space_gid][0] / upm
    return f, upm, adv_em, space_em


def nominal_width(text, size, adv_em, space_em):
    return sum((space_em if ch == " " else adv_em[ch]) * size for ch in text)


def wrap_space_first(tokens, size, adv_em, space_em, box_w):
    """空格优先贪心折行; 返回 (行列表, 硬切分次数, 丢弃空格总宽)。

    行以 (token 列表, 已占宽度) 表示: 折行时前置空格被显式跳过(其宽度计入
    dropped_spaces), 不留在行内; 行内词间空格保留并计入行宽。
    """
    lines, hard_splits, dropped = [], 0, 0.0
    cur, cur_w = [], 0.0
    sp_w = space_em * size
    for tok in tokens:
        tok_w = nominal_width(tok, size, adv_em, space_em)
        if tok_w > box_w:  # 整词超框: 回退硬切分
            hard_splits += 1
            piece, piece_w = "", 0.0
            for ch in tok:
                cw = adv_em[ch] * size
                if piece and piece_w + cw > box_w:
                    lines.append((piece, piece_w))
                    piece, piece_w = ch, cw
                else:
                    piece += ch
                    piece_w += cw
            if piece:
                tok, tok_w = piece, piece_w
            else:
                tok, tok_w = "", 0.0
        if not cur:
            cur, cur_w = [tok], tok_w
        elif cur_w + sp_w + tok_w <= box_w:
            cur.append(tok)
            cur_w += sp_w + tok_w
        else:
            lines.append((" ".join(cur), cur_w))
            dropped += sp_w  # 新行起点处的空格不渲染
            cur, cur_w = [tok], tok_w
    if cur:
        lines.append((" ".join(cur), cur_w))
    text_lines = [t for t, _ in lines]
    widths = [w for _, w in lines]
    return text_lines, widths, hard_splits, dropped


def wrap_hard(text, size, adv_em, space_em, box_w):
    """无空格反事实: 逐字硬折行(忽略空格的断点语义, 空格仍占宽)。"""
    lines, cur, cur_w = [], "", 0.0
    for ch in text:
        cw = (space_em if ch == " " else adv_em[ch]) * size
        if cur and cur_w + cw > box_w:
            lines.append(cur)
            cur, cur_w = ch, cw
        else:
            cur += ch
            cur_w += cw
    if cur:
        lines.append(cur)
    return lines


def main():
    _, upm, adv_em, space_em = load_font()
    tokens = CORPUS.split(" ")
    glyphs = [ch for ch in CORPUS if ch != " "]
    T = len(glyphs)
    cjk_like = [ch for ch in set(glyphs) if abs(adv_em[ch] - 1.0) < 1e-9]

    rows = []
    for size in SIZES:
        pil_font = ImageFont.truetype(FONT_PATH, size)
        sp_w = space_em * size

        # ---- 字宽误差: 名义(hmtx) vs 实测(FreeType) ----
        per_glyph = []
        for ch in sorted(set(glyphs)):
            nom = adv_em[ch] * size
            pil = pil_font.getlength(ch)
            per_glyph.append((ch, nom, pil, (pil - nom) / nom))
        rms_err = math.sqrt(sum(e * e for _, _, _, e in per_glyph) / len(per_glyph))
        cjk_err = sum((pil_font.getlength(ch) - size) / size for ch in cjk_like) / len(cjk_like)

        w_nom = nominal_width(CORPUS, size, adv_em, space_em)
        w_pil = pil_font.getlength(CORPUS)
        text_w_err = (w_pil - w_nom) / w_nom

        # ---- 单行容量上界: 框宽 / 字宽(1em) ----
        c0 = math.floor(BOX_W / size)

        # ---- 空格优先折行(名义宽度决策) ----
        lines, line_w_nom, hard, dropped_sp = wrap_space_first(tokens, size, adv_em, space_em, BOX_W)
        lines_hard = wrap_hard(CORPUS, size, adv_em, space_em, BOX_W)

        white_nom, white_pil, char_counts = [], [], []
        for ln, wl_nom in zip(lines, line_w_nom):
            wl_pil = pil_font.getlength(ln)
            white_nom.append(BOX_W - wl_nom)
            white_pil.append(BOX_W - wl_pil)
            char_counts.append(len(ln.replace(" ", "")))

        d_nom = sum(white_nom)
        d_pil = sum(white_pil)
        d_bar_nom = d_nom / len(lines)
        d_bar_pil = d_pil / len(lines)
        # 实际渲染进各行的文本宽 = 整段宽 - 折行时丢弃的行首空格
        w_rendered_nom = w_nom - dropped_sp
        w_rendered_pil = sum(pil_font.getlength(ln) for ln in lines)

        l_cap = math.ceil(T / c0)                       # 按容量上界估的最少行数
        l_min = math.ceil(w_nom / BOX_W)                # 连续宽度下界
        extra = len(lines) - l_cap
        extra_min = len(lines) - l_min

        # 先验预测的每行空白均值: 贪心词折行下浪费近似均匀于 [0, s+wsp], 取中值。
        # 分母用渲染文本宽(折行行首空格不渲染)。
        d_bar_pred = (size + sp_w) / 2.0
        l_est = math.ceil(w_rendered_nom / (BOX_W - d_bar_pred))

        # ---- 有效容量(以全角当量计): 实际排进框的 T 字 / 行数 ----
        eff_cap = T / len(lines)
        # 硬折行对照: 无词边界约束时的空白
        white_hard = [BOX_W - nominal_width(ln, size, adv_em, space_em) for ln in lines_hard]
        d_hard = sum(white_hard)

        rows.append({
            "size": size,
            "em": size,
            "spaceEm": round(space_em, 4),
            "spacePx": round(sp_w, 3),
            "box": round(BOX_W, 2),
            "C0": c0,
            "wTextNom": round(w_nom, 3),
            "wTextPil": round(w_pil, 3),
            "wRenderedNom": round(w_rendered_nom, 3),
            "wRenderedPil": round(w_rendered_pil, 3),
            "textWidthErr": round(text_w_err, 6),
            "cjkEmWidthErr": round(cjk_err, 6),
            "glyphRmsWidthErr": round(rms_err, 6),
            "glyphDetail": [
                {"ch": ch, "nom": round(n, 3), "pil": round(p, 3), "relErr": round(e, 6)}
                for ch, n, p, e in per_glyph
            ],
            "lines": len(lines),
            "linesHard": len(lines_hard),
            "hardSplits": hard,
            "droppedSpacesPx": round(dropped_sp, 3),
            "droppedSpaces": round(dropped_sp / sp_w, 3),
            "Lcap": l_cap,
            "Lmin": l_min,
            "extra": extra,
            "extraVsWidthBound": extra_min,
            "lineTexts": lines,
            "lineChars": char_counts,
            "lineWhiteNom": [round(x, 3) for x in white_nom],
            "lineWhitePil": [round(x, 3) for x in white_pil],
            "D_nom": round(d_nom, 3),
            "D_pil": round(d_pil, 3),
            "dBarNom": round(d_bar_nom, 3),
            "dBarPil": round(d_bar_pil, 3),
            "dBarPred": round(d_bar_pred, 3),
            "L_est": l_est,
            "estErr": l_est - len(lines),
            "effCap": round(eff_cap, 3),
            "lineTextsHard": lines_hard,
            "lineWhiteHard": [round(x, 3) for x in white_hard],
            "D_hard": round(d_hard, 3),
            "dBarHard": round(d_hard / len(lines_hard), 3),
            "totalSlots": len(lines) * c0,
            "raiseSlots": (len(lines) - 1) * c0,
            "raisePxNom": round((len(lines) - 1) * BOX_W - d_nom, 3),
            # 净抬高两种口径(全角当量字宽):
            # loose = 扣全部 D(含末行自然留白); strict = 只扣前 L-1 个断行空白
            "raiseCharsLoose": round(((len(lines) - 1) * BOX_W - d_nom) / size, 2),
            "raiseCharsStrict": round(((len(lines) - 1) * BOX_W - sum(white_nom[:-1])) / size, 2),
            "dBreakOnly": round(sum(white_nom[:-1]), 3),
            "efficiency": round(w_rendered_nom / (len(lines) * BOX_W), 4),
        })

    # 校准估计: 用 14 号(最小字号、填充最密)实测的 δ̄/s 作为无量纲空白强度,
    # 预测其余字号; δ̄ = k·s, L_est_cal = ceil(W_text / (W - k·s))
    ref = next(r for r in rows if r["size"] == 14)
    k_cal = ref["dBarNom"] / 14.0
    for r in rows:
        d_bar_cal = k_cal * r["size"]
        l_est_cal = math.ceil(r["wRenderedNom"] / (BOX_W - d_bar_cal))
        r["kCal"] = round(k_cal, 4)
        r["dBarCal"] = round(d_bar_cal, 3)
        r["L_estCal"] = l_est_cal
        r["estCalErr"] = l_est_cal - r["lines"]

    out = {
        "font": FONT_NAME,
        "fontFile": FONT_PATH,
        "unitsPerEm": upm,
        "screen": SCREEN_W,
        "boxFrac": BOX_FRAC,
        "box": round(BOX_W, 2),
        "corpus": CORPUS,
        "T": T,
        "spaceCount": CORPUS.count(" "),
        "wrapRule": "space-first greedy; hard-split fallback when a token exceeds the box",
        "whitespaceRule": "delta_i = W - rendered width of line i (trailing edge of last glyph)",
        "widthModel": {
            "nominal": "hmtx advance / unitsPerEm * size",
            "rendered": "PIL ImageFont.getlength (FreeType)",
        },
        "summary": {
            "extraLines": [r["extra"] for r in rows],
            "glyphRmsWidthErrPct": [round(r["glyphRmsWidthErr"] * 100, 4) for r in rows],
            "cjkEmWidthErrPct": [round(r["cjkEmWidthErr"] * 100, 4) for r in rows],
            "kCalFromSize14": round(next(r for r in rows if r["size"] == 14)["dBarNom"] / 14.0, 4),
        },
        "rows": rows,
    }
    os.makedirs(os.path.dirname(OUT), exist_ok=True)
    with open(OUT, "w", encoding="utf-8") as fh:
        json.dump(out, fh, ensure_ascii=False, indent=2)
    print(json.dumps(out, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
