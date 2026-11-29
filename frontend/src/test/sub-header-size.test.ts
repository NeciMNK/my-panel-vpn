import { describe, expect, it } from 'vitest';

import { AllSetting } from '@/models/setting';
import {
  estimateSubHeaderBytes,
  happPerAppListTooLong,
  SUB_HEADER_LIMIT,
} from '@/pages/settings/subHeaderSize';

const apps = Array.from({ length: 224 }, (_, i) => `com.vendor${i}.application.package`).join('\n');
const settings = (patch: Partial<AllSetting>) => Object.assign(new AllSetting(), patch);

describe('subscription header size estimate', () => {
  it('flags the 224-app list INCY used to receive inline uncompressed', () => {
    const incy = settings({ subIncyAppAutoDetect: true, subIncyPerAppList: apps });
    expect(apps.length).toBeGreaterThan(SUB_HEADER_LIMIT);
    // gzip keeps a list this repetitive under the limit; a 4x larger one is not.
    expect(estimateSubHeaderBytes(incy, 'incy')).toBeLessThan(SUB_HEADER_LIMIT);
    const huge = settings({
      subIncyAppAutoDetect: true,
      subPerAppList: `${apps}\n${apps}\n${apps}\n${apps}`,
    });
    expect(estimateSubHeaderBytes(huge, 'incy')).toBeGreaterThan(SUB_HEADER_LIMIT);
    expect(
      estimateSubHeaderBytes({ ...huge, subPerAppListUrl: true } as AllSetting, 'incy'),
    ).toBeLessThan(1024);
  });

  it('leaves a long Happ list out of the header, since it moves to the body', () => {
    const happ = settings({
      subHappAutoDetect: true,
      subHappPerAppMode: 'on',
      subPerAppList: apps,
    });
    expect(estimateSubHeaderBytes(happ, 'happ')).toBeLessThan(1024);
    const short = settings({
      subHappAutoDetect: true,
      subHappPerAppMode: 'on',
      subPerAppList: 'com.a\ncom.b',
    });
    expect(
      estimateSubHeaderBytes(short, 'happ') -
        estimateSubHeaderBytes(settings({ subHappAutoDetect: true }), 'happ'),
    ).toBe(
      'Per-App-Proxy-Mode'.length +
        'on'.length +
        4 +
        'Per-App-Proxy-List'.length +
        'com.a,com.b'.length +
        4,
    );
  });

  it('flags the long Happ list a JSON (auto-select) response goes without', () => {
    const long = settings({
      subHappAutoDetect: true,
      subHappPerAppMode: 'on',
      subPerAppList: apps,
    });
    expect(happPerAppListTooLong(long)).toBe(true);
    expect(happPerAppListTooLong({ ...long, subHappPerAppMode: 'off' } as AllSetting)).toBe(false);
    expect(happPerAppListTooLong({ ...long, subPerAppList: 'com.a' } as AllSetting)).toBe(false);
  });

  it('counts an inline Happ routing profile but not a remote URL', () => {
    const big = `happ://routing/add/${'A'.repeat(5000)}`;
    expect(estimateSubHeaderBytes(settings({ subRoutingRules: big }), 'happ')).toBeGreaterThan(
      SUB_HEADER_LIMIT,
    );
    expect(
      estimateSubHeaderBytes(
        settings({ subRoutingRules: 'https://example.com/route.json' }),
        'happ',
      ),
    ).toBeLessThan(1024);
  });
});
