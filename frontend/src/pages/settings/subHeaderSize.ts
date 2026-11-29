import type { AllSetting } from '@/models/setting';
import { toBase64Utf8 } from './happPresets';
import { isRemoteRoutingSource } from './subscriptionShared';

export type SubHeaderClient = 'happ' | 'incy';

// nginx's default proxy_buffer_size is one 4 KB page; past it the proxy answers
// 502 and the app shows a failed update, which is how the 224-app list broke.
export const SUB_HEADER_LIMIT = 4096;

// Mirrors the backend: Happ drops a list above this from the headers and INCY
// gzips one above its own threshold.
const HAPP_HEADER_LIST_MAX = 1024;
const INCY_GZIP_THRESHOLD = 512;
const INCY_GZIP_RATIO = 0.35;
// Status, Date, Content-Type, cache headers and Subscription-Userinfo.
const BASE_HEADER_BYTES = 420;

const header = (name: string, value: string) => (value ? name.length + value.length + 4 : 0);

export function joinPackageList(value: string): string {
  return value
    .split(/[,\n\r]/)
    .map((entry) => entry.trim())
    .filter(Boolean)
    .join(',');
}

function routingHeader(source: string): string {
  const value = source.trim();
  if (!value || isRemoteRoutingSource(value)) return '';
  if (value.startsWith('{')) {
    try {
      return 'happ://routing/onadd/' + toBase64Utf8(JSON.stringify(JSON.parse(value)));
    } catch {
      return '';
    }
  }
  return value;
}

const textHeader = (name: string, value: string) =>
  value.trim() ? header(name, 'base64:' + toBase64Utf8(value.trim())) : 0;

function happPerAppList(s: AllSetting): string {
  if (!s.subHappPerAppMode || s.subHappPerAppMode === 'off') return '';
  return joinPackageList(s.subHappPerAppList.trim() ? s.subHappPerAppList : s.subPerAppList);
}

const happPerAppHeaders = (s: AllSetting) =>
  happPerAppList(s)
    ? header('Per-App-Proxy-Mode', s.subHappPerAppMode) +
      header('Per-App-Proxy-List', happPerAppList(s))
    : 0;

// The backend drops both per-app headers in every format past this size; only a
// raw body still carries them as #per-app lines, a JSON one goes without.
export function happPerAppListTooLong(s: AllSetting): boolean {
  return s.subHappAutoDetect && happPerAppList(s).length > HAPP_HEADER_LIST_MAX;
}

export function estimateSubHeaderBytes(s: AllSetting, client: SubHeaderClient): number {
  let total = BASE_HEADER_BYTES;
  total += textHeader('Profile-Title', s.subTitle);
  total += header('Support-Url', s.subSupportUrl.trim());
  total += textHeader('Announce', s.subAnnounce);
  const shared = s.subPerAppList;

  if (client === 'happ') {
    const routing = routingHeader(s.subRoutingRules) || routingHeader(s.subJsonRoutingRules);
    total += header('Routing', routing);
    if (!s.subHappAutoDetect) return total;
    total += header('ProviderID', s.subHappProviderId.trim());
    total += header('New-Url', s.subHappNewUrl.trim());
    total += header('Fallback-Url', s.subHappFallbackUrl.trim());
    total += header('Sub-Info-Text', s.subHappSubInfoText.trim());
    total += header('Sub-Info-Button-Link', s.subHappSubInfoButtonLink.trim());
    total += header('Exclude-Routes', s.subHappExcludeRoutes.trim());
    total += header('Color-Profile', s.subHappColorProfile.trim());
    if (!happPerAppListTooLong(s)) total += happPerAppHeaders(s);
    return total;
  }

  const incyBodyRouting =
    s.subIncyEnableRouting && (s.subIncyRoutingFromHapp || s.subIncyRoutingRules.trim() !== '');
  if (!incyBodyRouting) total += header('Routing', routingHeader(s.subJsonRoutingRules));
  if (!s.subIncyAppAutoDetect) return total;
  total += textHeader('Profile-Description', s.subIncyProfileDescription);
  total += textHeader('Banner-Text', s.subIncyBannerText);
  total += header('Banner-Button-Url', s.subIncyBannerButtonUrl.trim());
  total += header('Announce-Url', s.subIncyAnnounceUrl.trim());
  const list = joinPackageList(s.subIncyPerAppList.trim() ? s.subIncyPerAppList : shared);
  if (list && s.subPerAppListUrl) {
    total += header('Per-App-Proxy-List', 'https://' + 'x'.repeat(60) + '/per-app.txt');
  } else if (list.length > INCY_GZIP_THRESHOLD) {
    total += 'Per-App-Proxy-List'.length + 16 + Math.ceil(list.length * INCY_GZIP_RATIO);
  } else {
    total += header('Per-App-Proxy-List', list);
  }
  return total;
}
