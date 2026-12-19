package com.simon.youtubereader.ui.rss

import com.simon.youtubereader.data.ArticleHtmlSanitizer
import com.simon.youtubereader.data.HtmlNode
import com.simon.youtubereader.data.ReadLaterHighlight
import com.simon.youtubereader.data.ReadLaterHighlightRange
import org.json.JSONArray
import org.json.JSONObject

/** Heading extracted from a block-indexed article for the outline tick rail and Chapters sheet. */
data class ArticleHeadingInfo(
    val block: Int,
    val level: Int,
    val title: String,
)

data class AnnotatedArticleHtml(
    val html: String,
    val headings: List<ArticleHeadingInfo>,
    val blockCount: Int,
)

/**
 * Stamps deterministic `data-block-index` attributes onto sanitized article HTML
 * using the same block-traversal rules as Go `core.ParseHTMLBlocks`, and supplies
 * the WebView selection-serialization & highlight-restoration script modeled on
 * `alienzhou/web-highlighter` (boundary normalization + relative block paths) and
 * `timdown/rangy` (serialize raw selection before DOM wrapping).
 */
object WebHighlighter {

    private val HEADING_TAGS = setOf("h1", "h2", "h3", "h4", "h5", "h6")
    private val CONTAINER_TAGS = setOf("div", "section", "article", "main")
    private val WHITESPACE = Regex("""\s+""")

    fun stampBlockIndices(sanitizedHtml: String): AnnotatedArticleHtml {
        if (sanitizedHtml.isBlank()) {
            return AnnotatedArticleHtml(html = "", headings = emptyList(), blockCount = 0)
        }
        val root = HtmlNode.parse(sanitizedHtml)
        val headings = ArrayList<ArticleHeadingInfo>()
        var nextIndex = 0

        fun visit(container: HtmlNode) {
            for (child in container.children) {
                if (child !is HtmlNode) continue
                when (val tag = child.tag) {
                    in HEADING_TAGS -> {
                        val idx = nextIndex++
                        child.attrs["data-block-index"] = idx.toString()
                        val title = cleanText(child.textContent())
                        if (title.isNotEmpty()) {
                            headings += ArticleHeadingInfo(
                                block = idx,
                                level = tag.drop(1).toIntOrNull() ?: 2,
                                title = title,
                            )
                        }
                    }
                    "p" -> {
                        val imgs = child.findAll("img")
                        val text = child.textContent().trim()
                        if (imgs.size == 1 && text.isEmpty()) {
                            child.attrs["data-block-index"] = (nextIndex++).toString()
                        } else if (text.isNotEmpty() || imgs.isNotEmpty() || child.first("a") != null) {
                            child.attrs["data-block-index"] = (nextIndex++).toString()
                        }
                    }
                    "blockquote", "pre", "img" -> {
                        child.attrs["data-block-index"] = (nextIndex++).toString()
                    }
                    "figure" -> {
                        val imgSrc = child.first("img")?.attrs?.get("src")?.trim().orEmpty()
                        if (imgSrc.isNotEmpty()) {
                            child.attrs["data-block-index"] = (nextIndex++).toString()
                        }
                    }
                    "ul", "ol" -> {
                        val hasNonEmptyItem = child.findAll("li").any { it.textContent().trim().isNotEmpty() }
                        if (hasNonEmptyItem) {
                            child.attrs["data-block-index"] = (nextIndex++).toString()
                        }
                    }
                    in CONTAINER_TAGS -> {
                        if (child.elementChildren().isNotEmpty()) {
                            visit(child)
                        } else if (child.textContent().trim().isNotEmpty()) {
                            child.attrs["data-block-index"] = (nextIndex++).toString()
                        }
                    }
                    else -> {
                        if (child.textContent().trim().isNotEmpty()) {
                            child.attrs["data-block-index"] = (nextIndex++).toString()
                        }
                    }
                }
            }
        }

        visit(root)
        val out = StringBuilder(sanitizedHtml.length + 128)
        for (child in root.children) {
            when (child) {
                is HtmlNode -> out.append(child.serialise())
                is String -> out.append(ArticleHtmlSanitizer.escapeText(child))
            }
        }
        return AnnotatedArticleHtml(
            html = out.toString(),
            headings = headings,
            blockCount = nextIndex,
        )
    }

    private fun cleanText(raw: String): String =
        WHITESPACE.replace(raw, " ").trim()

    private val HIGHLIGHT_COLORS = setOf("yellow", "blue", "green", "pink")

    /** Unknown or blank colours fall back to yellow so no stray value can style a mark. */
    internal fun normalizeHighlightColor(raw: String?): String {
        val clean = raw?.trim()?.lowercase().orEmpty()
        return if (clean in HIGHLIGHT_COLORS) clean else ReadLaterHighlight.DEFAULT_COLOR
    }

    fun encodeHighlightsJson(highlights: List<ReadLaterHighlight>): String {
        val arr = JSONArray()
        for (hl in highlights) {
            if (hl.deleted) continue
            val ranges = JSONArray()
            for (r in hl.ranges) {
                if (r.block < 0 || r.start < 0 || r.end <= r.start) continue
                ranges.put(
                    JSONObject()
                        .put("block", r.block)
                        .put("start", r.start)
                        .put("end", r.end),
                )
            }
            if (ranges.length() == 0) continue
            val obj = JSONObject()
                .put("id", hl.id)
                .put("color", normalizeHighlightColor(hl.color))
                .put("quote", hl.quote)
                .put("note", hl.note)
                .put("ranges", ranges)
            arr.put(obj)
        }
        return arr.toString()
    }

    data class SelectionPayload(
        val ranges: List<ReadLaterHighlightRange>,
        val quote: String,
    )

    fun parseSelectionJson(rawJson: String): SelectionPayload? {
        if (rawJson.isBlank()) return null
        return try {
            val obj = JSONObject(rawJson)
            val arr = obj.optJSONArray("ranges") ?: return null
            val ranges = ArrayList<ReadLaterHighlightRange>(arr.length())
            for (i in 0 until arr.length()) {
                val r = arr.optJSONObject(i) ?: continue
                ranges += ReadLaterHighlightRange(
                    block = r.optInt("block", -1),
                    start = r.optInt("start", -1),
                    end = r.optInt("end", -1),
                )
            }
            val quote = obj.optString("quote", "").trim()
            if (ranges.isEmpty() || quote.isEmpty()) null else SelectionPayload(ranges, quote)
        } catch (_: Exception) {
            null
        }
    }

    data class LayoutMetrics(
        val contentHeightCss: Float,
        val blockTopsCss: Map<Int, Float>,
        val headings: List<HeadingPosition>,
    )

    data class HeadingPosition(
        val block: Int,
        val title: String,
        val topCss: Float,
    )

    fun parseLayoutMetricsJson(rawJson: String): LayoutMetrics? {
        if (rawJson.isBlank()) return null
        return try {
            val obj = JSONObject(rawJson)
            val contentHeight = obj.optDouble("contentHeight", 0.0).toFloat()
            val blocksObj = obj.optJSONObject("blocks")
            val blockTops = LinkedHashMap<Int, Float>()
            if (blocksObj != null) {
                for (key in blocksObj.keys()) {
                    val idx = key.toIntOrNull() ?: continue
                    val top = blocksObj.optDouble(key, -1.0).toFloat()
                    if (top >= 0f) blockTops[idx] = top
                }
            }
            val headingsArr = obj.optJSONArray("headings")
            val headings = ArrayList<HeadingPosition>()
            if (headingsArr != null) {
                for (i in 0 until headingsArr.length()) {
                    val item = headingsArr.optJSONObject(i) ?: continue
                    val block = item.optInt("block", -1)
                    val top = item.optDouble("top", -1.0).toFloat()
                    val title = item.optString("title", "").trim()
                    if (block >= 0 && top >= 0f && title.isNotEmpty()) {
                        headings += HeadingPosition(block = block, title = title, topCss = top)
                    }
                }
            }
            LayoutMetrics(contentHeightCss = contentHeight, blockTopsCss = blockTops, headings = headings)
        } catch (_: Exception) {
            null
        }
    }

    /**
     * Self-contained WebView highlighter & layout reporter script.
     * Uses code-point (rune) offsets so highlights line up across Android and macOS.
     */
    fun script(nonce: String): String = """
        <script nonce="$nonce">
        (function() {
          if (window.__folioHighlighter) return;
          var bridge = window.FolioBridge || null;
          var article = document.querySelector('article') || document.body;
          var selTimer = null;
          var lastSelKey = '';

          function isIgnoredNode(node) {
            var cur = node.nodeType === 3 ? node.parentNode : node;
            while (cur && cur !== article) {
              if (cur.classList && (cur.classList.contains('ai-translation') || cur.classList.contains('folio-note-badge'))) {
                return true;
              }
              cur = cur.parentNode;
            }
            return false;
          }

          function collectTextNodes(blockEl) {
            var nodes = [];
            var walker = document.createTreeWalker(blockEl, NodeFilter.SHOW_TEXT, {
              acceptNode: function(node) {
                if (!node.nodeValue || node.nodeValue.length === 0) return NodeFilter.FILTER_REJECT;
                if (isIgnoredNode(node)) return NodeFilter.FILTER_REJECT;
                return NodeFilter.FILTER_ACCEPT;
              }
            });
            var cur;
            while ((cur = walker.nextNode())) nodes.push(cur);
            return nodes;
          }

          function utf16ToRunes(str, utf16Offset) {
            var clamped = Math.max(0, Math.min(utf16Offset, str.length));
            return Array.from(str.slice(0, clamped)).length;
          }

          function runesToUtf16(str, runeOffset) {
            if (runeOffset <= 0) return 0;
            var count = 0;
            var i = 0;
            while (i < str.length && count < runeOffset) {
              var code = str.codePointAt(i);
              i += code > 0xFFFF ? 2 : 1;
              count++;
            }
            return i;
          }

          function blockTextData(blockEl) {
            var nodes = collectTextNodes(blockEl);
            var raw = '';
            var meta = [];
            var runeCursor = 0;
            for (var i = 0; i < nodes.length; i++) {
              var val = nodes[i].nodeValue;
              var rLen = Array.from(val).length;
              meta.push({ node: nodes[i], startRune: runeCursor, endRune: runeCursor + rLen, value: val });
              raw += val;
              runeCursor += rLen;
            }
            var trimmedLeft = raw.replace(/^\s+/, '');
            var leadRunes = Array.from(raw).length - Array.from(trimmedLeft).length;
            var trimmed = trimmedLeft.replace(/\s+$/, '');
            var trimmedRunes = Array.from(trimmed).length;
            return { nodes: meta, leadRunes: leadRunes, text: trimmed, runeLength: trimmedRunes };
          }

          function snapToTextPoint(container, offset, isStart) {
            if (!container) return null;
            if (container.nodeType === 3) return { node: container, offset: offset };
            var children = container.childNodes;
            var idx = Math.max(0, Math.min(offset, children.length));
            var target = isStart ? children[idx] || children[idx - 1] : children[idx - 1] || children[idx];
            if (!target) return null;
            var nodes = collectTextNodes(target.nodeType === 3 ? target.parentNode : target);
            if (nodes.length === 0) return null;
            return isStart ? { node: nodes[0], offset: 0 } : { node: nodes[nodes.length - 1], offset: nodes[nodes.length - 1].nodeValue.length };
          }

          function serializeSelection() {
            var sel = window.getSelection();
            if (!sel || sel.rangeCount === 0 || sel.isCollapsed) return null;
            var range = sel.getRangeAt(0);
            var rawQuote = sel.toString().trim();
            if (!rawQuote) return null;
            var startPt = snapToTextPoint(range.startContainer, range.startOffset, true);
            var endPt = snapToTextPoint(range.endContainer, range.endOffset, false);
            if (!startPt || !endPt) return null;

            var blocks = article.querySelectorAll('[data-block-index]');
            var outRanges = [];
            for (var i = 0; i < blocks.length; i++) {
              var b = blocks[i];
              if (!range.intersectsNode(b)) continue;
              var blockIdx = parseInt(b.getAttribute('data-block-index'), 10);
              if (isNaN(blockIdx)) continue;
              var data = blockTextData(b);
              if (data.runeLength <= 0) continue;

              var bStart = -1;
              var bEnd = -1;
              for (var j = 0; j < data.nodes.length; j++) {
                var m = data.nodes[j];
                if (!range.intersectsNode(m.node)) continue;
                var localStart = (m.node === startPt.node) ? utf16ToRunes(m.value, startPt.offset) : 0;
                var localEnd = (m.node === endPt.node) ? utf16ToRunes(m.value, endPt.offset) : (m.endRune - m.startRune);
                var gStart = Math.max(0, (m.startRune + localStart) - data.leadRunes);
                var gEnd = Math.min(data.runeLength, (m.startRune + localEnd) - data.leadRunes);
                if (gEnd > gStart) {
                  if (bStart < 0 || gStart < bStart) bStart = gStart;
                  if (gEnd > bEnd) bEnd = gEnd;
                }
              }
              if (bEnd > bStart && bStart >= 0) {
                outRanges.push({ block: blockIdx, start: bStart, end: bEnd });
              }
            }
            if (outRanges.length === 0) return null;
            return { ranges: outRanges, quote: rawQuote };
          }

          function emitSelection() {
            if (!bridge || !bridge.onSelectionChanged) return;
            var payload = serializeSelection();
            var serialized = payload ? JSON.stringify(payload) : '';
            if (serialized === lastSelKey) return;
            lastSelKey = serialized;
            bridge.onSelectionChanged(serialized);
          }

          document.addEventListener('selectionchange', function() {
            if (selTimer) clearTimeout(selTimer);
            selTimer = setTimeout(emitSelection, 110);
          });

          function unwrapHighlights() {
            var marks = article.querySelectorAll('mark.folio-hl, span.folio-note-badge');
            for (var i = 0; i < marks.length; i++) {
              var el = marks[i];
              var parent = el.parentNode;
              if (!parent) continue;
              if (el.classList.contains('folio-note-badge')) {
                parent.removeChild(el);
              } else {
                while (el.firstChild) parent.insertBefore(el.firstChild, el);
                parent.removeChild(el);
              }
            }
            article.normalize();
          }

          function wrapBlockRange(blockEl, startRune, endRune, hl) {
            var data = blockTextData(blockEl);
            if (data.runeLength <= 0) return null;
            startRune = Math.max(0, Math.min(startRune, data.runeLength));
            endRune = Math.max(0, Math.min(endRune, data.runeLength));
            if (endRune <= startRune) return null;
            var targetStart = startRune + data.leadRunes;
            var targetEnd = endRune + data.leadRunes;
            var lastMark = null;
            for (var i = 0; i < data.nodes.length; i++) {
              var m = data.nodes[i];
              if (m.endRune <= targetStart || m.startRune >= targetEnd) continue;
              var localStartRune = Math.max(0, targetStart - m.startRune);
              var localEndRune = Math.min(m.endRune - m.startRune, targetEnd - m.startRune);
              if (localEndRune <= localStartRune) continue;

              var node = m.node;
              var uStart = runesToUtf16(node.nodeValue, localStartRune);
              var uEnd = runesToUtf16(node.nodeValue, localEndRune);
              if (uEnd <= uStart) continue;
              var mid = node;
              if (uStart > 0) {
                mid = node.splitText(uStart);
                uEnd -= uStart;
              }
              if (uEnd < mid.nodeValue.length) {
                mid.splitText(uEnd);
              }
              var mark = document.createElement('mark');
              mark.className = 'folio-hl';
              mark.setAttribute('data-hl-id', hl.id);
              var colorName = String(hl.color || '').trim().toLowerCase();
              if (['yellow', 'blue', 'green', 'pink'].indexOf(colorName) < 0) colorName = 'yellow';
              mark.setAttribute('data-hl-color', colorName);
              mid.parentNode.replaceChild(mark, mid);
              mark.appendChild(mid);
              lastMark = mark;
            }
            return lastMark;
          }

          function fallbackRangeForQuote(blockEl, quote) {
            if (!quote) return null;
            var data = blockTextData(blockEl);
            var idx = data.text.indexOf(quote);
            if (idx < 0) return null;
            var startRune = Array.from(data.text.slice(0, idx)).length;
            var endRune = startRune + Array.from(quote).length;
            return { start: startRune, end: endRune };
          }

          function applyHighlights(highlights) {
            unwrapHighlights();
            if (!Array.isArray(highlights) || highlights.length === 0) return;
            for (var i = 0; i < highlights.length; i++) {
              var hl = highlights[i];
              if (!hl || !Array.isArray(hl.ranges)) continue;
              var lastCreatedMark = null;
              for (var j = 0; j < hl.ranges.length; j++) {
                var r = hl.ranges[j];
                if (!r) continue;
                var blockIdx = parseInt(r.block, 10);
                var startRune = parseInt(r.start, 10);
                var endRune = parseInt(r.end, 10);
                if (isNaN(blockIdx) || blockIdx < 0) continue;
                if (isNaN(startRune) || isNaN(endRune) || startRune < 0 || endRune <= startRune) continue;
                var blockEl = article.querySelector('[data-block-index="' + blockIdx + '"]');
                if (!blockEl) continue;
                var mark = wrapBlockRange(blockEl, startRune, endRune, hl);
                if (!mark && hl.quote) {
                  var fb = fallbackRangeForQuote(blockEl, hl.quote);
                  if (fb) mark = wrapBlockRange(blockEl, fb.start, fb.end, hl);
                }
                if (mark) lastCreatedMark = mark;
              }
              if (lastCreatedMark && hl.note && hl.note.trim().length > 0) {
                var badge = document.createElement('span');
                badge.className = 'folio-note-badge';
                badge.setAttribute('data-hl-id', hl.id);
                badge.textContent = '✎';
                lastCreatedMark.parentNode.insertBefore(badge, lastCreatedMark.nextSibling);
              }
            }
          }

          article.addEventListener('click', function(e) {
            var target = e.target.closest ? e.target.closest('[data-hl-id]') : null;
            if (target && bridge && bridge.onHighlightTapped) {
              var sel = window.getSelection();
              if (sel && !sel.isCollapsed) return;
              bridge.onHighlightTapped(target.getAttribute('data-hl-id'));
            }
          });

          function reportLayout() {
            if (!bridge || !bridge.onLayoutMetrics) return;
            var blocks = {};
            var headings = [];
            var articleTop = article.getBoundingClientRect().top + window.scrollY;
            var els = article.querySelectorAll('[data-block-index]');
            for (var i = 0; i < els.length; i++) {
              var el = els[i];
              var idx = el.getAttribute('data-block-index');
              var rect = el.getBoundingClientRect();
              var top = Math.max(0, (rect.top + window.scrollY) - articleTop);
              blocks[idx] = Math.round(top);
              if (/^H[1-6]$/.test(el.tagName)) {
                var title = (el.textContent || '').replace(/\s+/g, ' ').trim();
                if (title) headings.push({ block: parseInt(idx, 10), top: Math.round(top), title: title });
              }
            }
            var h = Math.max(document.documentElement.scrollHeight, document.body.scrollHeight, 1);
            bridge.onLayoutMetrics(JSON.stringify({ contentHeight: h, blocks: blocks, headings: headings }));
          }

          var layoutTimer = null;
          function scheduleLayoutReport() {
            if (layoutTimer) clearTimeout(layoutTimer);
            layoutTimer = setTimeout(reportLayout, 80);
          }

          if (window.ResizeObserver) {
            new ResizeObserver(scheduleLayoutReport).observe(article);
          }
          window.addEventListener('load', scheduleLayoutReport);
          var imgs = article.querySelectorAll('img');
          for (var k = 0; k < imgs.length; k++) {
            imgs[k].addEventListener('load', scheduleLayoutReport);
          }

          window.__folioHighlighter = {
            applyHighlights: function(jsonStr) {
              try {
                var list = typeof jsonStr === 'string' ? JSON.parse(jsonStr) : jsonStr;
                applyHighlights(list);
                scheduleLayoutReport();
              } catch (_) {}
            },
            clearSelection: function() {
              lastSelKey = '';
              var sel = window.getSelection();
              if (sel) sel.removeAllRanges();
              if (bridge && bridge.onSelectionChanged) bridge.onSelectionChanged('');
            },
            flashHighlight: function(id) {
              var marks = article.querySelectorAll('mark.folio-hl[data-hl-id="' + id + '"]');
              for (var i = 0; i < marks.length; i++) {
                marks[i].classList.add('folio-hl-flash');
              }
              setTimeout(function() {
                for (var i = 0; i < marks.length; i++) {
                  marks[i].classList.remove('folio-hl-flash');
                }
              }, 900);
            },
            reportLayout: reportLayout
          };
          scheduleLayoutReport();
        })();
        </script>
    """.trimIndent()
}
