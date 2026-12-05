/**
 * 文章正文增强：公式（KaTeX）与 mermaid 图表按需渲染。
 *
 * 服务端只输出占位元素——公式是带 data-tex 的 .katex-math / .katex-display-math，
 * ```mermaid 代码块原样保留——由本脚本在正文实际用到时才加载对应的库，
 * 没有公式和图表的文章不为它们多下载 3MB。库自托管在 /plugins 下，版本与编辑器
 * 预览所用一致（见 pkg/md/assets.go，两处由单测钉住）。
 *
 * 时机：DOMContentLoaded 首次执行；PJAX 切换页面后通过 pjax:complete 重新扫描。
 * 深浅色切换后主题脚本会调用 runMermaid() 按新主题重绘图表。
 *
 * 注：用 var 与 function 声明，避免 PJAX 重新执行外部脚本时 let/const 重复声明
 * 抛 SyntaxError（与 code-copy.js 同策略）。
 */
;(function () {
    var ROOT = '#article-container';
    // 与 pkg/md/assets.go 保持一致
    var KATEX_JS = '/plugins/katex/0.16.33/katex.min.js';
    var KATEX_CSS = '/plugins/katex/0.16.33/katex.min.css';
    var MERMAID_JS = '/plugins/mermaid/11.12.3/mermaid.min.js';

    var scriptPromises = {};

    function loadScript(src, globalName) {
        if (window[globalName]) return Promise.resolve();
        if (!scriptPromises[src]) {
            scriptPromises[src] = new Promise(function (resolve, reject) {
                var el = document.createElement('script');
                el.src = src;
                el.onload = resolve;
                el.onerror = function () {
                    delete scriptPromises[src];
                    reject(new Error('load failed: ' + src));
                };
                document.head.appendChild(el);
            });
        }
        return scriptPromises[src];
    }

    function loadCss(href) {
        if (document.querySelector('link[data-post-enhance="' + href + '"]')) return;
        var el = document.createElement('link');
        el.rel = 'stylesheet';
        el.href = href;
        el.setAttribute('data-post-enhance', href);
        document.head.appendChild(el);
    }

    function toArray(nodes) {
        return Array.prototype.slice.call(nodes);
    }

    // 公式：源码同时在 data-tex 里，渲染失败或脚本没加载时读者看到的是 TeX 源码
    function renderMath(nodes) {
        loadCss(KATEX_CSS);
        loadScript(KATEX_JS, 'katex').then(function () {
            nodes.forEach(function (el) {
                if (el.dataset.katexRendered === '1') return;
                try {
                    window.katex.render(el.getAttribute('data-tex') || '', el, {
                        displayMode: el.classList.contains('katex-display-math'),
                        throwOnError: false
                    });
                    el.dataset.katexRendered = '1';
                } catch (e) {
                    /* 保留源码 */
                }
            });
        }).catch(function () {
            /* 加载失败：保留源码 */
        });
    }

    function isDark() {
        return document.documentElement.getAttribute('data-theme') === 'dark';
    }

    // securityLevel 用 strict：图表里不能带可执行的点击与脚本
    function initMermaid() {
        window.mermaid.initialize({
            startOnLoad: false,
            securityLevel: 'strict',
            theme: isDark() ? 'dark' : 'default'
        });
        return window.mermaid;
    }

    function renderInto(m, wrap, source, suffix) {
        return Promise.resolve()
            .then(function () {
                return m.render('post-mermaid-' + Date.now().toString(36) + '-' + suffix, source);
            })
            .then(function (result) {
                wrap.innerHTML = result.svg;
                if (typeof result.bindFunctions === 'function') {
                    result.bindFunctions(wrap);
                }
            });
    }

    function renderMermaid(codes) {
        loadScript(MERMAID_JS, 'mermaid')
            .then(initMermaid)
            .then(function (m) {
                return Promise.all(
                    codes.map(function (code, i) {
                        var pre = code.closest('pre');
                        if (!pre) return null;
                        var source = code.textContent;
                        var wrap = document.createElement('div');
                        wrap.className = 'mermaid-wrap';
                        // 源码留在节点上，切换深浅色时按新主题重绘
                        wrap.setAttribute('data-mermaid', source);
                        return renderInto(m, wrap, source, i).then(function () {
                            pre.replaceWith(wrap);
                        });
                    })
                );
            })
            .catch(function () {
                /* 语法错误或加载失败：保留源码块 */
            });
    }

    // 主题脚本切换深浅色时会调用；图表颜色跟主题走，需要重绘
    window.runMermaid = function () {
        var wraps = toArray(document.querySelectorAll(ROOT + ' .mermaid-wrap[data-mermaid]'));
        if (!wraps.length) return;
        loadScript(MERMAID_JS, 'mermaid')
            .then(initMermaid)
            .then(function (m) {
                return Promise.all(
                    wraps.map(function (wrap, i) {
                        return renderInto(m, wrap, wrap.getAttribute('data-mermaid'), 'r' + i);
                    })
                );
            })
            .catch(function () {});
    };

    function enhance() {
        var root = document.querySelector(ROOT);
        if (!root) return;
        var math = root.querySelectorAll('.katex-math, .katex-display-math');
        var diagrams = root.querySelectorAll('pre > code.language-mermaid');
        if (math.length) renderMath(toArray(math));
        if (diagrams.length) renderMermaid(toArray(diagrams));
    }

    document.addEventListener('DOMContentLoaded', enhance);
    document.addEventListener('pjax:complete', enhance);
})();
