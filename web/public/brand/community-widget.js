(function () {
  'use strict';

  var BRAND_QR_RE = /^\/brand\/[a-zA-Z0-9._/-]+\.(?:png|jpe?g|webp)$/;
  var DATA_QR_RE = /^data:image\/(?:png|jpeg|webp);base64,[A-Za-z0-9+/=\s]+$/;

  function isZh() {
    var lang = (document.documentElement && document.documentElement.lang || '').toLowerCase();
    return lang === '' || lang.indexOf('zh') === 0;
  }

  function labels() {
    if (isZh()) {
      return {
        fab: '用户群 / 联系',
        title: '用户群与联系方式',
        subtitle: '扫码加入官方交流群，或通过以下方式联系我们',
        groups: '用户交流群',
        contacts: '联系方式',
        joinGroup: '前往入群',
        openLink: '打开链接',
        sendEmail: '发送邮件',
        callPhone: '拨打电话',
        copy: '复制',
        copied: '已复制',
        close: '关闭',
        qrAlt: '二维码',
        kinds: {
          wechat: '微信 / 企微',
          email: '电子邮箱',
          phone: '联系电话',
          link: '链接',
          other: '联系'
        },
        defaultGroupName: 'KikoTeam 官方用户群1',
        defaultGroupDesc: '用微信或企业微信扫码加入',
        defaultIssueDesc: '提交问题反馈、缺陷报告与功能建议'
      };
    }
    return {
      fab: 'Community & Contact',
      title: 'Community & Contact',
      subtitle: 'Scan to join our user groups or reach out directly',
      groups: 'User Groups',
      contacts: 'Contact Us',
      joinGroup: 'Join group',
      openLink: 'Open link',
      sendEmail: 'Send email',
      callPhone: 'Call',
      copy: 'Copy',
      copied: 'Copied',
      close: 'Close',
      qrAlt: 'QR code',
      kinds: {
        wechat: 'WeChat / WeCom',
        email: 'Email',
        phone: 'Phone',
        link: 'Link',
        other: 'Contact'
      },
      defaultGroupName: 'KikoTeam Official User Group 1',
      defaultGroupDesc: 'Scan with WeChat or WeCom to join',
      defaultIssueDesc: 'Report bugs, ask questions, and suggest features'
    };
  }

  function safeQrSrc(raw) {
    if (typeof raw !== 'string') return '';
    var s = raw.trim();
    if (!s) return '';
    if (BRAND_QR_RE.test(s) && s.indexOf('..') === -1) return s;
    if (DATA_QR_RE.test(s)) return s;
    try {
      var u = new URL(s);
      if (u.protocol === 'https:' && u.host) return s;
    } catch (_) {
      return '';
    }
    return '';
  }

  function safeLink(raw) {
    if (typeof raw !== 'string') return '';
    var s = raw.trim();
    if (!s) return '';
    try {
      var u = new URL(s);
      if ((u.protocol === 'https:' || u.protocol === 'http:') && u.host) return s;
    } catch (_) {
      return '';
    }
    return '';
  }

  function fallbackInfo() {
    var L = labels();
    return {
      enabled: true,
      groups: [
        {
          name: L.defaultGroupName,
          description: L.defaultGroupDesc,
          qr_image: '/brand/community-group-qr.jpg',
          link_url: ''
        }
      ],
      contacts: [
        {
          kind: 'link',
          label: 'GitHub Issues',
          value: 'https://github.com/unrealm-ai/kikoteam/issues',
          description: L.defaultIssueDesc,
          qr_image: ''
        }
      ]
    };
  }

  function normalizeInfo(raw) {
    if (!raw || typeof raw !== 'object' || typeof raw.enabled !== 'boolean') return null;
    var groups = Array.isArray(raw.groups)
      ? raw.groups
          .filter(function (g) { return g && typeof g === 'object'; })
          .map(function (g) {
            return {
              name: typeof g.name === 'string' ? g.name.trim() : '',
              description: typeof g.description === 'string' ? g.description.trim() : '',
              qr_image: safeQrSrc(g.qr_image),
              link_url: safeLink(g.link_url)
            };
          })
          .filter(function (g) { return g.name && (g.qr_image || g.link_url); })
      : [];
    var kinds = { wechat: 1, email: 1, phone: 1, link: 1, other: 1 };
    var contacts = Array.isArray(raw.contacts)
      ? raw.contacts
          .filter(function (c) { return c && typeof c === 'object'; })
          .map(function (c) {
            return {
              kind: typeof c.kind === 'string' && kinds[c.kind] ? c.kind : 'other',
              label: typeof c.label === 'string' ? c.label.trim() : '',
              value: typeof c.value === 'string' ? c.value.trim() : '',
              description: typeof c.description === 'string' ? c.description.trim() : '',
              qr_image: safeQrSrc(c.qr_image)
            };
          })
          .filter(function (c) { return c.label && (c.value || c.qr_image); })
      : [];
    var active = raw.enabled && (groups.length > 0 || contacts.length > 0);
    return {
      enabled: active,
      groups: active ? groups : [],
      contacts: active ? contacts : []
    };
  }

  function injectStyles() {
    if (document.getElementById('kiko-community-widget-style')) return;
    var style = document.createElement('style');
    style.id = 'kiko-community-widget-style';
    style.textContent =
      '.kiko-cw-fab{position:fixed;right:20px;bottom:20px;z-index:80;display:inline-flex;align-items:center;gap:8px;padding:10px 16px;border-radius:999px;border:1px solid rgba(11,18,16,.14);background:#ffffff;color:#0b1210;font:600 13.5px/1 -apple-system,BlinkMacSystemFont,"PingFang SC",system-ui,sans-serif;box-shadow:0 12px 30px -10px rgba(11,18,16,.24);cursor:pointer;transition:transform .18s ease,box-shadow .18s ease,border-color .18s ease;}' +
      '.kiko-cw-fab:hover{transform:translateY(-2px);border-color:#2bcf99;box-shadow:0 16px 36px -10px rgba(11,18,16,.3);}' +
      '.kiko-cw-fab svg{color:#159f73;flex:0 0 auto;}' +
      '.kiko-cw-backdrop{position:fixed;inset:0;z-index:2600;background:rgba(11,18,16,.56);backdrop-filter:blur(6px);-webkit-backdrop-filter:blur(6px);display:flex;align-items:center;justify-content:center;padding:20px;}' +
      '.kiko-cw-dialog{width:min(620px,100%);max-height:min(86vh,740px);display:flex;flex-direction:column;background:#ffffff;color:#111815;border:1px solid #e2e8e5;border-radius:16px;box-shadow:0 24px 64px rgba(15,23,20,.24);overflow:hidden;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Segoe UI",system-ui,sans-serif;}' +
      '.kiko-cw-head{display:flex;align-items:flex-start;justify-content:space-between;gap:14px;padding:20px 22px 16px;border-bottom:1px solid #e2e8e5;}' +
      '.kiko-cw-head h2{margin:0;font-size:18px;line-height:1.35;font-weight:600;font-family:inherit;color:#111815;}' +
      '.kiko-cw-head p{margin:4px 0 0;font-size:13px;line-height:1.5;color:#5a6b63;}' +
      '.kiko-cw-close{width:32px;height:32px;border-radius:8px;border:0;background:transparent;color:#5a6b63;cursor:pointer;display:inline-flex;align-items:center;justify-content:center;font-size:18px;}' +
      '.kiko-cw-close:hover{background:#eef3f1;color:#111815;}' +
      '.kiko-cw-body{padding:18px 22px 22px;overflow-y:auto;display:flex;flex-direction:column;gap:20px;}' +
      '.kiko-cw-sec{display:flex;flex-direction:column;gap:12px;}' +
      '.kiko-cw-sec h3{margin:0;font-size:13px;font-weight:600;color:#5a6b63;font-family:inherit;}' +
      '.kiko-cw-groups{display:grid;grid-template-columns:repeat(auto-fit,minmax(220px,1fr));gap:14px;}' +
      '.kiko-cw-groups.is-single{grid-template-columns:minmax(0,1fr);}' +
      '.kiko-cw-group{background:#f8faf9;border:1px solid #e2e8e5;border-radius:12px;padding:16px;display:flex;flex-direction:column;align-items:center;text-align:center;gap:12px;}' +
      '.kiko-cw-qr{width:100%;max-width:240px;background:#ffffff;border:1px solid rgba(17,24,21,.08);border-radius:10px;padding:8px;}' +
      '.kiko-cw-qr img{display:block;width:100%;max-height:290px;object-fit:contain;border-radius:6px;}' +
      '.kiko-cw-group strong{font-size:15px;font-weight:600;color:#111815;word-break:break-word;}' +
      '.kiko-cw-group p{margin:0;font-size:13px;line-height:1.55;color:#5a6b63;word-break:break-word;}' +
      '.kiko-cw-join{display:inline-flex;align-items:center;gap:4px;padding:6px 14px;border-radius:8px;background:#159f73;color:#ffffff;font-size:13px;font-weight:500;text-decoration:none;}' +
      '.kiko-cw-join:hover{opacity:.9;}' +
      '.kiko-cw-contacts{display:flex;flex-direction:column;gap:10px;}' +
      '.kiko-cw-contact{background:#f8faf9;border:1px solid #e2e8e5;border-radius:12px;padding:14px 16px;display:flex;align-items:flex-start;gap:14px;}' +
      '.kiko-cw-contact-qr{flex:0 0 92px;width:92px;background:#ffffff;border:1px solid rgba(17,24,21,.08);border-radius:8px;padding:5px;}' +
      '.kiko-cw-contact-qr img{display:block;width:100%;max-height:124px;object-fit:contain;border-radius:4px;}' +
      '.kiko-cw-contact-main{min-width:0;flex:1 1 auto;display:flex;flex-direction:column;gap:4px;}' +
      '.kiko-cw-contact-top{display:flex;align-items:center;gap:8px;flex-wrap:wrap;}' +
      '.kiko-cw-pill{font-size:11px;font-weight:600;padding:2px 7px;border-radius:999px;background:rgba(43,207,153,.14);color:#0f7656;}' +
      '.kiko-cw-contact-top strong{font-size:14px;font-weight:600;color:#111815;word-break:break-word;}' +
      '.kiko-cw-val{margin:0;font-size:13px;font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;color:#111815;word-break:break-all;}' +
      '.kiko-cw-desc{margin:0;font-size:12.5px;line-height:1.5;color:#5a6b63;word-break:break-word;}' +
      '.kiko-cw-actions{margin-top:6px;display:flex;align-items:center;gap:8px;flex-wrap:wrap;}' +
      '.kiko-cw-btn{display:inline-flex;align-items:center;gap:4px;padding:4px 10px;border-radius:6px;border:1px solid #e2e8e5;background:#ffffff;color:#111815;font-size:12px;font-weight:500;text-decoration:none;cursor:pointer;}' +
      '.kiko-cw-btn:hover{border-color:#159f73;color:#0f7656;}' +
      '@media(max-width:560px){.kiko-cw-fab{right:14px;bottom:14px;padding:9px 14px;font-size:13px;}.kiko-cw-contact{flex-direction:column;}}';
    document.head.appendChild(style);
  }

  function copyValue(text, btn, L) {
    var done = function () {
      btn.textContent = L.copied;
      setTimeout(function () { btn.textContent = L.copy; }, 2000);
    };
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(done, function () {});
      return;
    }
    var ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand('copy'); done(); } catch (_) {}
    ta.remove();
  }

  var state = { info: null, backdrop: null, fab: null };

  function closeModal() {
    if (state.backdrop) {
      state.backdrop.remove();
      state.backdrop = null;
    }
  }

  function openModal() {
    if (!state.info || !state.info.enabled) return;
    closeModal();
    injectStyles();
    var L = labels();
    var info = state.info;

    var backdrop = document.createElement('div');
    backdrop.className = 'kiko-cw-backdrop';
    backdrop.setAttribute('role', 'presentation');
    backdrop.addEventListener('click', function (e) {
      if (e.target === backdrop) closeModal();
    });

    var dialog = document.createElement('section');
    dialog.className = 'kiko-cw-dialog';
    dialog.setAttribute('role', 'dialog');
    dialog.setAttribute('aria-modal', 'true');
    dialog.setAttribute('aria-label', L.title);

    var head = document.createElement('header');
    head.className = 'kiko-cw-head';
    var titleWrap = document.createElement('div');
    var h2 = document.createElement('h2');
    h2.textContent = L.title;
    var sub = document.createElement('p');
    sub.textContent = L.subtitle;
    titleWrap.appendChild(h2);
    titleWrap.appendChild(sub);
    var closeBtn = document.createElement('button');
    closeBtn.type = 'button';
    closeBtn.className = 'kiko-cw-close';
    closeBtn.setAttribute('aria-label', L.close);
    closeBtn.textContent = '×';
    closeBtn.addEventListener('click', closeModal);
    head.appendChild(titleWrap);
    head.appendChild(closeBtn);
    dialog.appendChild(head);

    var body = document.createElement('div');
    body.className = 'kiko-cw-body';

    if (info.groups.length > 0) {
      var gSec = document.createElement('section');
      gSec.className = 'kiko-cw-sec';
      var gh3 = document.createElement('h3');
      gh3.textContent = L.groups;
      gSec.appendChild(gh3);

      var gGrid = document.createElement('div');
      gGrid.className = 'kiko-cw-groups' + (info.groups.length === 1 ? ' is-single' : '');
      info.groups.forEach(function (g) {
        var card = document.createElement('article');
        card.className = 'kiko-cw-group';
        if (g.qr_image) {
          var qrWrap = document.createElement('div');
          qrWrap.className = 'kiko-cw-qr';
          var img = document.createElement('img');
          img.src = g.qr_image;
          img.alt = g.name + ' ' + L.qrAlt;
          img.loading = 'lazy';
          qrWrap.appendChild(img);
          card.appendChild(qrWrap);
        }
        var strong = document.createElement('strong');
        strong.textContent = g.name;
        card.appendChild(strong);
        if (g.description) {
          var p = document.createElement('p');
          p.textContent = g.description;
          card.appendChild(p);
        }
        if (g.link_url) {
          var link = document.createElement('a');
          link.className = 'kiko-cw-join';
          link.href = g.link_url;
          link.target = '_blank';
          link.rel = 'noopener noreferrer';
          link.textContent = L.joinGroup + ' ↗';
          card.appendChild(link);
        }
        gGrid.appendChild(card);
      });
      gSec.appendChild(gGrid);
      body.appendChild(gSec);
    }

    if (info.contacts.length > 0) {
      var cSec = document.createElement('section');
      cSec.className = 'kiko-cw-sec';
      var ch3 = document.createElement('h3');
      ch3.textContent = L.contacts;
      cSec.appendChild(ch3);

      var cList = document.createElement('div');
      cList.className = 'kiko-cw-contacts';
      info.contacts.forEach(function (c) {
        var card = document.createElement('article');
        card.className = 'kiko-cw-contact';
        if (c.qr_image) {
          var qrWrap = document.createElement('div');
          qrWrap.className = 'kiko-cw-contact-qr';
          var img = document.createElement('img');
          img.src = c.qr_image;
          img.alt = c.label + ' ' + L.qrAlt;
          img.loading = 'lazy';
          qrWrap.appendChild(img);
          card.appendChild(qrWrap);
        }
        var main = document.createElement('div');
        main.className = 'kiko-cw-contact-main';
        var top = document.createElement('div');
        top.className = 'kiko-cw-contact-top';
        var pill = document.createElement('span');
        pill.className = 'kiko-cw-pill';
        pill.textContent = L.kinds[c.kind] || L.kinds.other;
        var label = document.createElement('strong');
        label.textContent = c.label;
        top.appendChild(pill);
        top.appendChild(label);
        main.appendChild(top);

        if (c.value) {
          var val = document.createElement('p');
          val.className = 'kiko-cw-val';
          val.textContent = c.value;
          main.appendChild(val);
        }
        if (c.description) {
          var desc = document.createElement('p');
          desc.className = 'kiko-cw-desc';
          desc.textContent = c.description;
          main.appendChild(desc);
        }
        var actions = document.createElement('div');
        actions.className = 'kiko-cw-actions';
        var href = '';
        var actText = '';
        if (c.kind === 'email' && c.value) {
          href = 'mailto:' + c.value;
          actText = L.sendEmail;
        } else if (c.kind === 'phone' && c.value) {
          href = 'tel:' + c.value.replace(/\s+/g, '');
          actText = L.callPhone;
        } else if (c.kind === 'link' && safeLink(c.value)) {
          href = safeLink(c.value);
          actText = L.openLink + ' ↗';
        }
        if (href) {
          var a = document.createElement('a');
          a.className = 'kiko-cw-btn';
          a.href = href;
          if (c.kind === 'link') {
            a.target = '_blank';
            a.rel = 'noopener noreferrer';
          }
          a.textContent = actText;
          actions.appendChild(a);
        }
        if (c.value && c.kind !== 'link') {
          var copyBtn = document.createElement('button');
          copyBtn.type = 'button';
          copyBtn.className = 'kiko-cw-btn';
          copyBtn.textContent = L.copy;
          copyBtn.addEventListener('click', function () { copyValue(c.value, copyBtn, L); });
          actions.appendChild(copyBtn);
        }
        if (actions.childNodes.length > 0) main.appendChild(actions);
        card.appendChild(main);
        cList.appendChild(card);
      });
      cSec.appendChild(cList);
      body.appendChild(cSec);
    }

    dialog.appendChild(body);
    backdrop.appendChild(dialog);
    document.body.appendChild(backdrop);
    state.backdrop = backdrop;
  }

  function applyVisibility(info) {
    state.info = info;
    var show = Boolean(info && info.enabled);
    var wraps = document.querySelectorAll('[data-kiko-community-wrap]');
    for (var i = 0; i < wraps.length; i++) {
      wraps[i].hidden = !show;
    }
    var triggers = document.querySelectorAll('[data-kiko-community-trigger]');
    for (var j = 0; j < triggers.length; j++) {
      var el = triggers[j];
      el.hidden = !show;
      if (!el.__kikoCommunityBound) {
        el.__kikoCommunityBound = true;
        el.addEventListener('click', function (ev) {
          ev.preventDefault();
          openModal();
        });
      }
    }
    if (document.body && document.body.getAttribute('data-kiko-community-fab') === 'true') {
      if (show && !state.fab) {
        injectStyles();
        var L = labels();
        var fab = document.createElement('button');
        fab.type = 'button';
        fab.className = 'kiko-cw-fab';
        fab.setAttribute('aria-label', L.title);
        fab.setAttribute('data-testid', 'landing-community-fab');
        var svgNS = 'http://www.w3.org/2000/svg';
        var svg = document.createElementNS(svgNS, 'svg');
        svg.setAttribute('width', '16');
        svg.setAttribute('height', '16');
        svg.setAttribute('viewBox', '0 0 24 24');
        svg.setAttribute('fill', 'none');
        svg.setAttribute('stroke', 'currentColor');
        svg.setAttribute('stroke-width', '2');
        svg.setAttribute('stroke-linecap', 'round');
        svg.setAttribute('stroke-linejoin', 'round');
        svg.setAttribute('aria-hidden', 'true');
        var p1 = document.createElementNS(svgNS, 'path');
        p1.setAttribute('d', 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2');
        var c1 = document.createElementNS(svgNS, 'circle');
        c1.setAttribute('cx', '9');
        c1.setAttribute('cy', '7');
        c1.setAttribute('r', '4');
        var p2 = document.createElementNS(svgNS, 'path');
        p2.setAttribute('d', 'M22 21v-2a4 4 0 0 0-3-3.87');
        var p3 = document.createElementNS(svgNS, 'path');
        p3.setAttribute('d', 'M16 3.13a4 4 0 0 1 0 7.75');
        svg.appendChild(p1);
        svg.appendChild(c1);
        svg.appendChild(p2);
        svg.appendChild(p3);
        var span = document.createElement('span');
        span.textContent = L.fab;
        fab.appendChild(svg);
        fab.appendChild(span);
        fab.addEventListener('click', openModal);
        document.body.appendChild(fab);
        state.fab = fab;
      } else if (!show && state.fab) {
        state.fab.remove();
        state.fab = null;
      }
    }
  }

  function init() {
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && state.backdrop) closeModal();
    });
    if (typeof fetch !== 'function') {
      applyVisibility(fallbackInfo());
      return;
    }
    fetch('/api/v1/community', {
      headers: { Accept: 'application/json' },
      credentials: 'same-origin'
    })
      .then(function (res) {
        if (!res.ok) throw new Error('status_' + res.status);
        return res.json();
      })
      .then(function (data) {
        var parsed = normalizeInfo(data);
        applyVisibility(parsed || fallbackInfo());
      })
      .catch(function () {
        applyVisibility(fallbackInfo());
      });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
