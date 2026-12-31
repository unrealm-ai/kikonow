(function () {
  'use strict';

  var BRAND_QR_RE = /^\/brand\/[a-zA-Z0-9._/-]+\.(?:png|jpe?g|webp)$/;
  var DATA_QR_RE = /^data:image\/(?:png|jpeg|webp);base64,[A-Za-z0-9+/=\s]+$/;
  var LEGAL_SLUG_RE = /^[a-z0-9][a-z0-9-]{0,63}$/;
  var ICP_FILING_URL = 'https://beian.miit.gov.cn/';
  var MPS_FILING_BASE_URL = 'https://beian.mps.gov.cn/';

  function isZhTw() {
    var lang = ((document.documentElement && document.documentElement.lang) || '').toLowerCase();
    return lang === 'zh-tw' || lang === 'zh-hk' || lang === 'zh-mo' || lang.indexOf('zh-hant') === 0;
  }

  function isZh() {
    if (isZhTw()) return false;
    var lang = ((document.documentElement && document.documentElement.lang) || '').toLowerCase();
    return lang === '' || lang.indexOf('zh') === 0;
  }

  function isKo() {
    return ((document.documentElement && document.documentElement.lang) || '').toLowerCase().indexOf('ko') === 0;
  }

  function isJa() {
    return ((document.documentElement && document.documentElement.lang) || '').toLowerCase().indexOf('ja') === 0;
  }

  function isAr() {
    return ((document.documentElement && document.documentElement.lang) || '').toLowerCase().indexOf('ar') === 0;
  }

  function isVi() {
    return ((document.documentElement && document.documentElement.lang) || '').toLowerCase().indexOf('vi') === 0;
  }

  function labels() {
    if (isVi()) {
      return {
        fab: 'Liên hệ', title: 'Liên hệ',
        subtitle: 'Quét mã QR để tham gia nhóm WeChat hoặc liên hệ với chúng tôi qua các kênh bên dưới.',
        wechatGroup: 'Nhóm WeChat', wechatHint: 'Quét mã bằng WeChat hoặc WeCom để tham gia.',
        contacts: 'Thông tin liên hệ', kindEmail: 'Email', kindPhone: 'Điện thoại',
        sendEmail: 'Gửi email', callPhone: 'Gọi điện', copy: 'Sao chép', copied: 'Đã sao chép',
        company: 'Công ty', close: 'Đóng', qrAlt: 'Mã QR nhóm WeChat'
      };
    }
    if (isZhTw()) {
      return {
        fab: '聯絡我們',
        title: '聯絡我們',
        subtitle: '掃描 QR Code 加入微信交流群，或透過以下方式聯絡我們',
        wechatGroup: '微信交流群',
        wechatHint: '使用微信或企業微信掃描加入',
        contacts: '聯絡方式',
        kindEmail: '電子郵件',
        kindPhone: '聯絡電話',
        sendEmail: '傳送郵件',
        callPhone: '撥打電話',
        copy: '複製',
        copied: '已複製',
        company: '所屬公司',
        close: '關閉',
        qrAlt: '微信交流群 QR Code'
      };
    }
    if (isZh()) {
      return {
        fab: '联系我们',
        title: '联系我们',
        subtitle: '扫码加入微信交流群，或通过以下方式联系我们',
        wechatGroup: '微信交流群',
        wechatHint: '使用微信或企业微信扫码加入',
        contacts: '联系方式',
        kindEmail: '电子邮箱',
        kindPhone: '联系电话',
        sendEmail: '发送邮件',
        callPhone: '拨打电话',
        copy: '复制',
        copied: '已复制',
        company: '所属公司',
        close: '关闭',
        qrAlt: '微信交流群二维码'
      };
    }
    if (isKo()) {
      return {
        fab: '문의하기', title: '문의하기',
        subtitle: 'QR 코드를 스캔하여 WeChat 그룹에 참여하거나 아래 연락처로 문의하세요.',
        wechatGroup: 'WeChat 그룹', wechatHint: 'WeChat 또는 WeCom으로 스캔하여 그룹에 참여하세요.',
        contacts: '연락처', kindEmail: '이메일', kindPhone: '전화번호',
        sendEmail: '이메일 보내기', callPhone: '전화 걸기', copy: '복사', copied: '복사됨',
        company: '소속 회사', close: '닫기', qrAlt: 'WeChat 그룹 QR 코드'
      };
    }
    if (isJa()) {
      return {
        fab: 'お問い合わせ',
        title: 'お問い合わせ',
        subtitle: 'QR コードを読み取って WeChat グループに参加するか、以下よりお問い合わせください',
        wechatGroup: 'WeChat グループ',
        wechatHint: 'WeChat または WeCom でスキャンして参加',
        contacts: '連絡先',
        kindEmail: 'メール',
        kindPhone: '電話',
        sendEmail: 'メールを送る',
        callPhone: '電話をかける',
        copy: 'コピー',
        copied: 'コピー済み',
        company: '運営会社',
        close: '閉じる',
        qrAlt: 'WeChat グループ QR コード'
      };
    }
    if (isAr()) {
      return {
        fab: 'تواصل معنا',
        title: 'تواصل معنا',
        subtitle: 'امسح رمز QR للانضمام إلى مجموعة WeChat أو تواصل معنا مباشرة عبر القنوات التالية',
        wechatGroup: 'مجموعة WeChat',
        wechatHint: 'امسح الرمز عبر WeChat أو WeCom للانضمام',
        contacts: 'قنوات التواصل',
        kindEmail: 'البريد الإلكتروني',
        kindPhone: 'الهاتف',
        sendEmail: 'إرسال بريد',
        callPhone: 'اتصال',
        copy: 'نسخ',
        copied: 'تم النسخ',
        company: 'الشركة',
        close: 'إغلاق',
        qrAlt: 'رمز QR لمجموعة WeChat'
      };
    }
    return {
      fab: 'Contact Us',
      title: 'Contact Us',
      subtitle: 'Scan to join our WeChat group or reach out directly',
      wechatGroup: 'WeChat Group',
      wechatHint: 'Scan with WeChat or WeCom to join',
      contacts: 'Contact Channels',
      kindEmail: 'Email',
      kindPhone: 'Phone',
      sendEmail: 'Send email',
      callPhone: 'Call',
      copy: 'Copy',
      copied: 'Copied',
      company: 'Company',
      close: 'Close',
      qrAlt: 'WeChat group QR code'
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
      if (u.protocol === 'https:' && u.host && !u.username && !u.password) return s;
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
      if ((u.protocol === 'https:' || u.protocol === 'http:') && u.host && !u.username && !u.password) return s;
    } catch (_) {
      return '';
    }
    return '';
  }

  function validEmail(raw) {
    if (typeof raw !== 'string') return false;
    var s = raw.trim();
    if (!s || s.length > 254 || /\s/.test(s)) return false;
    var parts = s.split('@');
    if (parts.length !== 2 || !parts[0] || !parts[1]) return false;
    var domain = parts[1];
    return domain.indexOf('.') > 0 && domain.charAt(domain.length - 1) !== '.';
  }

  function mpsFilingUrl(filing) {
    var m = /\d{8,}/.exec(filing || '');
    return m ? 'https://beian.mps.gov.cn/#/query/webSearch?code=' + m[0] : MPS_FILING_BASE_URL;
  }

  function fallbackInfo() {
    return {
      wechat_group_qr: '/brand/community-group-qr.jpg',
      contact_emails: ['public@weizhilingyu.com'],
      contact_phone: '',
      icp_filing: '浙ICP备2023040519号-3',
      public_security_filing: '',
      company_name: '杭州未知领域有限公司',
      company_website: 'https://weizhilingyu.com',
      legal: { enabled: false, documents: [] }
    };
  }

  function normalizeLegal(raw) {
    if (!raw || typeof raw !== 'object' || raw.enabled !== true || !Array.isArray(raw.documents)) {
      return { enabled: false, documents: [] };
    }
    var seen = {};
    var docs = [];
    for (var i = 0; i < raw.documents.length && docs.length < 12; i++) {
      var item = raw.documents[i];
      if (!item || typeof item !== 'object') continue;
      if (item.show_in_footer === false) continue;
      var slug = typeof item.slug === 'string' ? item.slug.trim().toLowerCase() : '';
      if (!LEGAL_SLUG_RE.test(slug) || seen[slug]) continue;
      var titleZh = typeof item.title_zh === 'string' ? item.title_zh.trim() : '';
      var titleEn = typeof item.title_en === 'string' ? item.title_en.trim() : '';
      if (!titleZh && !titleEn) continue;
      seen[slug] = true;
      docs.push({ slug: slug, title_zh: titleZh, title_en: titleEn });
    }
    return { enabled: docs.length > 0, documents: docs };
  }

  function normalizeInfo(raw) {
    if (!raw || typeof raw !== 'object' || typeof raw.wechat_group_qr !== 'string' || !Array.isArray(raw.contact_emails)) {
      return null;
    }
    var seen = {};
    var emails = [];
    for (var i = 0; i < raw.contact_emails.length && emails.length < 3; i++) {
      var item = raw.contact_emails[i];
      if (typeof item !== 'string') continue;
      var trimmed = item.trim();
      var key = trimmed.toLowerCase();
      if (!validEmail(trimmed) || seen[key]) continue;
      seen[key] = true;
      emails.push(trimmed);
    }
    return {
      wechat_group_qr: safeQrSrc(raw.wechat_group_qr),
      contact_emails: emails,
      contact_phone: typeof raw.contact_phone === 'string' ? raw.contact_phone.trim() : '',
      icp_filing: typeof raw.icp_filing === 'string' ? raw.icp_filing.trim() : '',
      public_security_filing: typeof raw.public_security_filing === 'string' ? raw.public_security_filing.trim() : '',
      company_name: typeof raw.company_name === 'string' ? raw.company_name.trim() : '',
      company_website: safeLink(raw.company_website),
      legal: normalizeLegal(raw.legal)
    };
  }

  function hasContact(info) {
    return Boolean(info && (info.wechat_group_qr || info.contact_emails.length > 0 || info.contact_phone));
  }

  function injectStyles() {
    if (document.getElementById('kiko-site-widget-style')) return;
    var style = document.createElement('style');
    style.id = 'kiko-site-widget-style';
    style.textContent = [
      '.kiko-sw-fab{position:fixed;right:22px;bottom:24px;z-index:2400;display:inline-flex;align-items:center;gap:8px;padding:10px 16px;border-radius:999px;border:1px solid rgba(15,23,20,.1);background:#111815;color:#fff;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Segoe UI",system-ui,sans-serif;font-size:13px;font-weight:500;cursor:pointer;box-shadow:0 12px 32px rgba(15,23,20,.22);transition:transform 160ms ease,background-color 160ms ease}',
      '.kiko-sw-fab:hover{transform:translateY(-2px);background:#159f73}',
      '.kiko-sw-backdrop{position:fixed;inset:0;z-index:2600;background:rgba(11,18,16,.56);backdrop-filter:blur(6px);-webkit-backdrop-filter:blur(6px);display:flex;align-items:center;justify-content:center;padding:20px}',
      '.kiko-sw-dialog{width:min(520px,100%);max-height:min(86vh,720px);display:flex;flex-direction:column;background:#fff;color:#111815;border:1px solid #e2e8e5;border-radius:16px;box-shadow:0 24px 64px rgba(15,23,20,.24);overflow:hidden;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Segoe UI",system-ui,sans-serif}',
      '.kiko-sw-head{display:flex;align-items:flex-start;justify-content:space-between;gap:16px;padding:20px 22px 16px;border-bottom:1px solid #e2e8e5}',
      '.kiko-sw-head h2{margin:0;font-size:18px;line-height:1.35;font-weight:600;color:#111815}',
      '.kiko-sw-head p{margin:4px 0 0;font-size:13px;line-height:1.5;color:#5a6b63}',
      '.kiko-sw-close{flex:0 0 auto;width:32px;height:32px;border-radius:8px;border:0;background:transparent;color:#5a6b63;cursor:pointer;display:inline-flex;align-items:center;justify-content:center;font-size:18px;line-height:1}',
      '.kiko-sw-close:hover{background:#eef3f1;color:#111815}',
      '.kiko-sw-body{padding:18px 22px 22px;overflow-y:auto;display:flex;flex-direction:column;gap:18px}',
      '.kiko-sw-sec{display:flex;flex-direction:column;gap:10px}',
      '.kiko-sw-sec-title{margin:0;font-size:13px;font-weight:600;color:#5a6b63}',
      '.kiko-sw-qr-card{background:#f8faf9;border:1px solid #e2e8e5;border-radius:12px;padding:18px 16px;display:flex;flex-direction:column;align-items:center;text-align:center;gap:10px}',
      '.kiko-sw-qr{width:204px;height:204px;background:#fff;border:1px solid rgba(17,24,21,.08);border-radius:10px;padding:8px;display:flex;align-items:center;justify-content:center}',
      '.kiko-sw-qr img{display:block;width:100%;height:100%;object-fit:contain;border-radius:6px}',
      '.kiko-sw-qr-hint{margin:0;font-size:13px;color:#5a6b63}',
      '.kiko-sw-contacts{display:flex;flex-direction:column;gap:10px}',
      '.kiko-sw-contact{background:#f8faf9;border:1px solid #e2e8e5;border-radius:12px;padding:12px 14px;display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}',
      '.kiko-sw-contact-top{display:flex;align-items:center;gap:8px;flex-wrap:wrap;min-width:0}',
      '.kiko-sw-pill{font-size:11px;font-weight:600;padding:2px 7px;border-radius:999px;background:rgba(43,207,153,.14);color:#0f7656;white-space:nowrap}',
      '.kiko-sw-val{font-size:13.5px;font-family:ui-monospace,SFMono-Regular,Menlo,Monaco,Consolas,monospace;color:#111815;word-break:break-all}',
      '.kiko-sw-actions{display:flex;align-items:center;gap:8px;flex-wrap:wrap}',
      '.kiko-sw-act{display:inline-flex;align-items:center;gap:4px;padding:4px 10px;border-radius:6px;border:1px solid #e2e8e5;background:#fff;color:#111815;font-size:12px;font-weight:500;text-decoration:none;cursor:pointer}',
      '.kiko-sw-act:hover{border-color:#159f73;color:#0f7656}',
      '.kiko-sw-company{padding-top:12px;border-top:1px solid #e2e8e5;display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;font-size:12.5px;color:#5a6b63}',
      '.kiko-sw-company a{color:#0f7656;text-decoration:none;font-weight:500}',
      '.kiko-sw-company a:hover{text-decoration:underline}',
      '.kiko-sw-mps-link{display:inline-flex;align-items:center;gap:4px}',
      'html[dir="rtl"] .kiko-sw-fab{right:auto;left:22px}',
      'html[dir="rtl"] .kiko-sw-val{direction:ltr;unicode-bidi:isolate}',
      '@media (max-width:560px){.kiko-sw-fab{right:14px;bottom:16px;padding:9px 14px}html[dir="rtl"] .kiko-sw-fab{right:auto;left:14px}}'
    ].join('\n');
    document.head.appendChild(style);
  }

  var state = { info: null, backdrop: null, fab: null };

  function closeModal() {
    if (state.backdrop && state.backdrop.parentNode) {
      state.backdrop.parentNode.removeChild(state.backdrop);
    }
    state.backdrop = null;
  }

  function copyValue(btn, text, copiedLabel, normalLabel) {
    var done = function () {
      btn.textContent = copiedLabel;
      setTimeout(function () { btn.textContent = normalLabel; }, 2000);
    };
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(done).catch(function () {});
      return;
    }
    try {
      var ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      if (document.execCommand('copy')) done();
      ta.remove();
    } catch (_) {}
  }

  function openModal() {
    if (!hasContact(state.info)) return;
    closeModal();
    injectStyles();
    var L = labels();
    var info = state.info;
    var hasDirectContact = info.contact_emails.length > 0 || Boolean(info.contact_phone);

    var backdrop = document.createElement('div');
    backdrop.className = 'kiko-sw-backdrop';
    backdrop.setAttribute('data-testid', 'site-contact-modal-backdrop');
    backdrop.addEventListener('click', function (ev) {
      if (ev.target === backdrop) closeModal();
    });

    var dialog = document.createElement('section');
    dialog.className = 'kiko-sw-dialog';
    dialog.setAttribute('role', 'dialog');
    dialog.setAttribute('aria-modal', 'true');
    dialog.setAttribute('aria-label', L.title);
    dialog.setAttribute('data-testid', 'site-contact-modal');

    var head = document.createElement('header');
    head.className = 'kiko-sw-head';
    var titleWrap = document.createElement('div');
    var h2 = document.createElement('h2');
    h2.textContent = L.title;
    titleWrap.appendChild(h2);
    if (info.wechat_group_qr && hasDirectContact) {
      var sub = document.createElement('p');
      sub.textContent = L.subtitle;
      titleWrap.appendChild(sub);
    }
    var closeBtn = document.createElement('button');
    closeBtn.type = 'button';
    closeBtn.className = 'kiko-sw-close';
    closeBtn.setAttribute('aria-label', L.close);
    closeBtn.textContent = '×';
    closeBtn.addEventListener('click', closeModal);
    head.appendChild(titleWrap);
    head.appendChild(closeBtn);
    dialog.appendChild(head);

    var body = document.createElement('div');
    body.className = 'kiko-sw-body';

    if (info.wechat_group_qr) {
      var qrSec = document.createElement('section');
      qrSec.className = 'kiko-sw-sec';
      var qrTitle = document.createElement('h3');
      qrTitle.className = 'kiko-sw-sec-title';
      qrTitle.textContent = L.wechatGroup;
      qrSec.appendChild(qrTitle);

      var qrCard = document.createElement('div');
      qrCard.className = 'kiko-sw-qr-card';
      var frame = document.createElement('div');
      frame.className = 'kiko-sw-qr';
      var img = document.createElement('img');
      img.src = info.wechat_group_qr;
      img.alt = L.qrAlt;
      frame.appendChild(img);
      qrCard.appendChild(frame);
      var hint = document.createElement('p');
      hint.className = 'kiko-sw-qr-hint';
      hint.textContent = L.wechatHint;
      qrCard.appendChild(hint);
      qrSec.appendChild(qrCard);
      body.appendChild(qrSec);
    }

    if (hasDirectContact) {
      var cSec = document.createElement('section');
      cSec.className = 'kiko-sw-sec';
      var cTitle = document.createElement('h3');
      cTitle.className = 'kiko-sw-sec-title';
      cTitle.textContent = L.contacts;
      cSec.appendChild(cTitle);

      var cList = document.createElement('div');
      cList.className = 'kiko-sw-contacts';

      info.contact_emails.forEach(function (email) {
        var card = document.createElement('article');
        card.className = 'kiko-sw-contact';
        var top = document.createElement('div');
        top.className = 'kiko-sw-contact-top';
        var pill = document.createElement('span');
        pill.className = 'kiko-sw-pill';
        pill.textContent = L.kindEmail;
        var val = document.createElement('span');
        val.className = 'kiko-sw-val';
        val.textContent = email;
        top.appendChild(pill);
        top.appendChild(val);

        var actions = document.createElement('div');
        actions.className = 'kiko-sw-actions';
        var mailLink = document.createElement('a');
        mailLink.className = 'kiko-sw-act';
        mailLink.href = 'mailto:' + email;
        mailLink.textContent = L.sendEmail;
        actions.appendChild(mailLink);
        var copyBtn = document.createElement('button');
        copyBtn.type = 'button';
        copyBtn.className = 'kiko-sw-act';
        copyBtn.textContent = L.copy;
        copyBtn.addEventListener('click', function () {
          copyValue(copyBtn, email, L.copied, L.copy);
        });
        actions.appendChild(copyBtn);

        card.appendChild(top);
        card.appendChild(actions);
        cList.appendChild(card);
      });

      if (info.contact_phone) {
        var phoneCard = document.createElement('article');
        phoneCard.className = 'kiko-sw-contact';
        var pTop = document.createElement('div');
        pTop.className = 'kiko-sw-contact-top';
        var pPill = document.createElement('span');
        pPill.className = 'kiko-sw-pill';
        pPill.textContent = L.kindPhone;
        var pVal = document.createElement('span');
        pVal.className = 'kiko-sw-val';
        pVal.textContent = info.contact_phone;
        pTop.appendChild(pPill);
        pTop.appendChild(pVal);

        var pActions = document.createElement('div');
        pActions.className = 'kiko-sw-actions';
        var telLink = document.createElement('a');
        telLink.className = 'kiko-sw-act';
        telLink.href = 'tel:' + info.contact_phone.replace(/\s+/g, '');
        telLink.textContent = L.callPhone;
        pActions.appendChild(telLink);
        var pCopy = document.createElement('button');
        pCopy.type = 'button';
        pCopy.className = 'kiko-sw-act';
        pCopy.textContent = L.copy;
        pCopy.addEventListener('click', function () {
          copyValue(pCopy, info.contact_phone, L.copied, L.copy);
        });
        pActions.appendChild(pCopy);

        phoneCard.appendChild(pTop);
        phoneCard.appendChild(pActions);
        cList.appendChild(phoneCard);
      }

      cSec.appendChild(cList);
      body.appendChild(cSec);
    }

    if (info.company_name || info.company_website) {
      var footer = document.createElement('div');
      footer.className = 'kiko-sw-company';
      var lbl = document.createElement('span');
      lbl.textContent = L.company;
      footer.appendChild(lbl);
      if (info.company_website) {
        var compLink = document.createElement('a');
        compLink.href = info.company_website;
        compLink.target = '_blank';
        compLink.rel = 'noopener noreferrer';
        compLink.textContent = info.company_name || info.company_website;
        footer.appendChild(compLink);
      } else {
        var compSpan = document.createElement('span');
        compSpan.textContent = info.company_name;
        footer.appendChild(compSpan);
      }
      body.appendChild(footer);
    }

    dialog.appendChild(body);
    backdrop.appendChild(dialog);
    document.body.appendChild(backdrop);
    state.backdrop = backdrop;
  }

  function hydrateCompany(info) {
    var hasCompany = Boolean(info && (info.company_name || info.company_website));
    var wraps = document.querySelectorAll('[data-kiko-site-company-wrap]');
    for (var i = 0; i < wraps.length; i++) {
      wraps[i].hidden = !hasCompany;
    }
    var els = document.querySelectorAll('[data-kiko-site-company]');
    for (var j = 0; j < els.length; j++) {
      var el = els[j];
      el.hidden = !hasCompany;
      if (!hasCompany) continue;
      var text = info.company_name || info.company_website;
      el.textContent = text;
      if (el.tagName === 'A') {
        if (info.company_website) {
          el.setAttribute('href', info.company_website);
          el.setAttribute('target', '_blank');
          el.setAttribute('rel', 'noopener noreferrer');
        } else {
          el.removeAttribute('href');
          el.removeAttribute('target');
          el.removeAttribute('rel');
        }
      }
    }
  }

  function createShieldIcon() {
    var svgNS = 'http://www.w3.org/2000/svg';
    var svg = document.createElementNS(svgNS, 'svg');
    svg.setAttribute('width', '13');
    svg.setAttribute('height', '13');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('fill', 'none');
    svg.setAttribute('stroke', 'currentColor');
    svg.setAttribute('stroke-width', '2');
    svg.setAttribute('stroke-linecap', 'round');
    svg.setAttribute('stroke-linejoin', 'round');
    svg.setAttribute('aria-hidden', 'true');
    var p = document.createElementNS(svgNS, 'path');
    p.setAttribute('d', 'M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z');
    svg.appendChild(p);
    return svg;
  }

  function hydrateMeta(info) {
    var containers = document.querySelectorAll('[data-kiko-site-meta]');
    if (!containers.length) return;
    var legalDocs = info && info.legal && info.legal.enabled ? info.legal.documents : [];
    var hasMeta = Boolean(
      info && (info.contact_emails.length > 0 || info.contact_phone || info.icp_filing || info.public_security_filing || legalDocs.length > 0)
    );
    var zh = isZh();
    var zhTw = isZhTw();
    for (var i = 0; i < containers.length; i++) {
      var el = containers[i];
      el.hidden = !hasMeta;
      while (el.firstChild) el.removeChild(el.firstChild);
      if (!hasMeta) continue;

      legalDocs.forEach(function (doc) {
        var legalA = document.createElement('a');
        legalA.href = '/legal/' + encodeURIComponent(doc.slug) + (zh ? '' : zhTw ? '?lang=zh-tw' : isKo() ? '?lang=ko' : isJa() ? '?lang=ja' : isAr() ? '?lang=ar' : isVi() ? '?lang=vi' : '?lang=en');
        legalA.textContent = (zh || zhTw) ? (doc.title_zh || doc.title_en) : (doc.title_en || doc.title_zh);
        legalA.setAttribute('data-kiko-site-legal', doc.slug);
        el.appendChild(legalA);
      });

      info.contact_emails.forEach(function (email) {
        var a = document.createElement('a');
        a.href = 'mailto:' + email;
        a.textContent = email;
        el.appendChild(a);
      });

      if (info.contact_phone) {
        var phoneA = document.createElement('a');
        phoneA.href = 'tel:' + info.contact_phone.replace(/\s+/g, '');
        phoneA.textContent = info.contact_phone;
        el.appendChild(phoneA);
      }

      if (info.icp_filing) {
        var icpA = document.createElement('a');
        icpA.href = ICP_FILING_URL;
        icpA.target = '_blank';
        icpA.rel = 'noopener noreferrer';
        icpA.textContent = info.icp_filing;
        el.appendChild(icpA);
      }

      if (info.public_security_filing) {
        var mpsA = document.createElement('a');
        mpsA.href = mpsFilingUrl(info.public_security_filing);
        mpsA.target = '_blank';
        mpsA.rel = 'noopener noreferrer';
        mpsA.className = 'kiko-sw-mps-link';
        mpsA.appendChild(createShieldIcon());
        var span = document.createElement('span');
        span.textContent = info.public_security_filing;
        mpsA.appendChild(span);
        el.appendChild(mpsA);
      }
    }
  }

  function applyInfo(info) {
    state.info = info;
    var showContact = hasContact(info);
    var wraps = document.querySelectorAll('[data-kiko-site-contact-wrap]');
    for (var i = 0; i < wraps.length; i++) {
      wraps[i].hidden = !showContact;
    }
    var triggers = document.querySelectorAll('[data-kiko-site-contact-trigger]');
    for (var j = 0; j < triggers.length; j++) {
      var el = triggers[j];
      el.hidden = !showContact;
      if (!el.__kikoSiteContactBound) {
        el.__kikoSiteContactBound = true;
        el.addEventListener('click', function (ev) {
          ev.preventDefault();
          openModal();
        });
      }
    }
    if (document.body && document.body.getAttribute('data-kiko-site-contact-fab') === 'true') {
      if (showContact && !state.fab) {
        injectStyles();
        var L = labels();
        var fab = document.createElement('button');
        fab.type = 'button';
        fab.className = 'kiko-sw-fab';
        fab.setAttribute('aria-label', L.title);
        fab.setAttribute('data-testid', 'landing-site-contact-fab');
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
      } else if (!showContact && state.fab) {
        state.fab.remove();
        state.fab = null;
      }
    }
    hydrateCompany(info);
    hydrateMeta(info);
  }

  function rememberLanguage(event) {
    var link = event.currentTarget;
    var lang = link.getAttribute('hreflang');
    if (!lang || event.defaultPrevented || link.origin !== window.location.origin) return;
    try {
      // The workbench normalizes both short and regional hreflang codes on entry.
      window.localStorage.setItem('kiko_locale', lang);
    } catch (e) {
      // Navigation still works if the browser blocks storage.
    }
  }

  function init() {
    var languageLinks = document.querySelectorAll(
      'a.k-lang-switch[hreflang], a.lang-link[hreflang], .k-footer-langs a[hreflang], .foot-locales a[hreflang]'
    );
    for (var i = 0; i < languageLinks.length; i++) {
      languageLinks[i].addEventListener('click', rememberLanguage);
    }
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && state.backdrop) closeModal();
    });
    if (typeof fetch !== 'function') {
      applyInfo(fallbackInfo());
      return;
    }
    fetch('/api/v1/site', {
      headers: { Accept: 'application/json' },
      credentials: 'same-origin'
    })
      .then(function (res) {
        if (!res.ok) throw new Error('status_' + res.status);
        return res.json();
      })
      .then(function (data) {
        var parsed = normalizeInfo(data);
        applyInfo(parsed || fallbackInfo());
      })
      .catch(function () {
        applyInfo(fallbackInfo());
      });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
