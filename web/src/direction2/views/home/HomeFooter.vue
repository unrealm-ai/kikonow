<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import SiteContactModal from '../../components/SiteContactModal.vue';
import {
  ICP_FILING_URL,
  footerLegalDocuments,
  hasSiteContactInfo,
  hasSiteFilingInfo,
  isSafeSiteLink,
  loadSiteInfo,
  publicSecurityFilingUrl,
  siteInfo,
} from '../../api/site';
import { legalDocumentPath, localizedLegalTitle } from '../../api/legal';
import { angelUrl, blogUrl, docsUrl, landingUrl, useI18n, withLangQuery } from '../../i18n';
import type { HomeTheme } from '../../api/home';

defineProps<{ theme: HomeTheme }>();

const { t, locale } = useI18n();
const contactOpen = ref(false);
const employeesHref = computed(() => (locale.value === 'zh-CN' ? '/employees' : withLangQuery('/employees')));
const showFooterMeta = computed(() =>
  Boolean(siteInfo.value.contact_emails.length > 0 || siteInfo.value.contact_phone || hasSiteFilingInfo.value),
);

onMounted(() => {
  void loadSiteInfo();
});
</script>

<template>
  <footer class="home-footer">
    <div class="footer-container footer-inner">
      <span class="footer-brand">
        <img :src="theme === 'dark' ? '/brand/mark-dark.svg' : '/brand/mark.svg'" alt="" width="22" height="18" />
        <strong>KIKO</strong>
        <template v-if="siteInfo.company_name || isSafeSiteLink(siteInfo.company_website)">
          <span aria-hidden="true">·</span>
          <a
            v-if="isSafeSiteLink(siteInfo.company_website)"
            :href="siteInfo.company_website"
            target="_blank"
            rel="noopener noreferrer"
            class="footer-company-link"
            data-testid="home-site-company"
          >{{ siteInfo.company_name || siteInfo.company_website }}</a>
          <span v-else data-testid="home-site-company">{{ siteInfo.company_name }}</span>
        </template>
      </span>
      <nav :aria-label="t('home.footer.navAria')">
        <a :href="employeesHref">{{ t('home.footer.employees') }}</a>
        <a :href="landingUrl()">{{ t('home.footer.product') }}</a>
        <a :href="docsUrl()">{{ t('home.footer.docs') }}</a>
        <a :href="blogUrl()">{{ t('home.footer.blog') }}</a>
        <a :href="angelUrl()">{{ t('home.footer.angel') }}</a>
        <a href="https://github.com/unrealm-ai/kikonow" target="_blank" rel="noopener noreferrer">{{ t('home.footer.github') }}</a>
        <a
          v-for="doc in footerLegalDocuments"
          :key="doc.slug"
          :href="legalDocumentPath(doc.slug, locale)"
          :data-testid="`home-legal-${doc.slug}`"
        >{{ localizedLegalTitle(doc, locale) }}</a>
        <button
          v-if="hasSiteContactInfo"
          type="button"
          class="footer-community-btn"
          data-testid="home-site-contact-trigger"
          @click="contactOpen = true"
        >{{ t('home.footer.contact') }}</button>
      </nav>
    </div>
    <div v-if="showFooterMeta" class="footer-container footer-meta" data-testid="home-site-meta">
      <a
        v-for="email in siteInfo.contact_emails"
        :key="email"
        :href="`mailto:${email}`"
        class="footer-meta-link"
      >{{ email }}</a>
      <a
        v-if="siteInfo.contact_phone"
        :href="`tel:${siteInfo.contact_phone.replace(/\s+/g, '')}`"
        class="footer-meta-link"
      >{{ siteInfo.contact_phone }}</a>
      <a
        v-if="siteInfo.icp_filing"
        :href="ICP_FILING_URL"
        target="_blank"
        rel="noopener noreferrer"
        class="footer-meta-link"
        data-testid="home-site-icp"
      >{{ siteInfo.icp_filing }}</a>
      <a
        v-if="siteInfo.public_security_filing"
        :href="publicSecurityFilingUrl(siteInfo.public_security_filing)"
        target="_blank"
        rel="noopener noreferrer"
        class="footer-meta-link footer-meta-link--mps"
        data-testid="home-site-mps"
      >
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
        </svg>
        <span>{{ siteInfo.public_security_filing }}</span>
      </a>
    </div>
  </footer>
  <SiteContactModal v-model:show="contactOpen" :theme="theme" />
</template>

<style scoped>
.footer-container { max-width: 1440px; margin: 0 auto; padding: 0 56px; }
@media (max-width: 1279px) {
  .footer-container { padding: 0 32px; }
}
.home-footer { border-top: 1px solid var(--home-divider); }
.footer-inner { padding-top: 26px; padding-bottom: 22px; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 16px; font-size: 13px; color: var(--home-faint); }
.footer-brand { display: inline-flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.footer-brand strong { color: var(--home-text); letter-spacing: 0.06em; }
.footer-company-link { color: inherit; text-decoration: none; }
.footer-company-link:hover { color: var(--home-text); }
.footer-inner nav { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 20px; }
.footer-inner nav a { color: inherit; text-decoration: none; }
.footer-inner nav a:hover,
.footer-community-btn:hover,
.footer-meta-link:hover { color: var(--home-text); }
.footer-community-btn { appearance: none; border: 0; background: transparent; padding: 0; font: inherit; color: inherit; cursor: pointer; }
.footer-meta { padding-top: 0; padding-bottom: 24px; display: flex; flex-wrap: wrap; align-items: center; gap: 8px 18px; font-size: 12px; color: var(--home-faint); }
.footer-meta-link { display: inline-flex; align-items: center; gap: 5px; color: inherit; text-decoration: none; }
@media (max-width: 767px) {
  .footer-container { padding: 0 16px; }
}
</style>
