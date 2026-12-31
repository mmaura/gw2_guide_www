// Search entry of the account page, for both indexes. Its anchors are those of
// components/pages/AccountPage.astro.
import { HISTORY_API } from "../config.js";
import { t } from "../i18n/index.js";
import { anchor, path } from "../routes.js";

export function accountSearchEntry(lang) {
  const excerpt = (name, title, text) => ({ t: title, a: name ? anchor(name, lang) : "", x: text });
  return {
    f: "compte", t: t(lang, "accountPage.title"), u: path("account", lang), s: [
      excerpt("", "", t(lang, "accountPage.searchIntro")),
      excerpt("apiKey", t(lang, "accountPage.apiKeyTitle"), t(lang, "accountPage.searchApiKey")),
      ...(HISTORY_API ? [
        excerpt("profile", t(lang, "accountPage.profileTitle"), t(lang, "accountPage.searchProfile")),
        excerpt("devices", t(lang, "accountPage.devicesTitle"), t(lang, "accountPage.searchDevices")),
        excerpt("upload", t(lang, "accountPage.uploadTitle"), t(lang, "accountPage.searchUpload")),
      ] : []),
      excerpt("features", t(lang, "accountPage.featuresTitle"), t(lang, "accountPage.searchFeatures")),
      excerpt("dataProtection", t(lang, "accountPage.protectionTitle"), t(lang, "accountPage.searchProtection")),
    ],
  };
}
