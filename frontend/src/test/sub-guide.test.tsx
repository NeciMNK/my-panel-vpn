import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, screen } from '@testing-library/react';

import SubGuideTab from '@/pages/sub/SubGuideTab';
import { parseGuide, safeGuideHref } from '@/pages/sub/guideMarkdown';

import { renderWithProviders } from './test-utils';

afterEach(cleanup);

describe('subscription guide markdown', () => {
  it('parses the blocks a sub-guide.html replacement needs', () => {
    const blocks = parseGuide(
      '## Android\n1. Install **v2rayNG**\n2. Open [Happ](happ://add/x)\n\n```\nline one\nline two\n```\n- a\n- b',
    );
    expect(blocks.map((block) => block.type)).toEqual(['heading', 'list', 'code', 'list']);
    expect(blocks[2]).toEqual({ type: 'code', text: 'line one\nline two' });
    expect(blocks[1]).toMatchObject({ ordered: true });
    expect(blocks[3]).toMatchObject({ ordered: false });
  });

  it.each([
    ['javascript:alert(1)', null],
    [' data:text/html,x', null],
    ['/relative', null],
    ['https://example.com', 'https://example.com'],
    ['v2raytun://import/abc', 'v2raytun://import/abc'],
  ])('href %s -> %s', (href, want) => {
    expect(safeGuideHref(href)).toBe(want);
  });

  it('renders admin HTML as text, never as markup', () => {
    renderWithProviders(
      <SubGuideTab
        guide={'<img src=x onerror=alert(1)> [x](javascript:alert(1))'}
        exports={null}
        onCopy={() => {}}
      />,
    );
    expect(document.querySelector('img')).toBeNull();
    expect(document.querySelector('a')).toBeNull();
    expect(screen.getByText(/<img src=x onerror=alert\(1\)>/)).toBeTruthy();
  });

  it('copies a code block and each routing export exactly', () => {
    const onCopy = vi.fn<(value: string) => void>();
    renderWithProviders(
      <SubGuideTab
        guide={'```\nhttps://sub.example/abc\n```'}
        exports={{ v2rayngRules: '[{"remarks":"Final"}]', v2raytunProfile: 'eyJpZCI6IngifQ==' }}
        onCopy={onCopy}
      />,
    );
    const buttons = screen.getAllByRole('button', { name: 'Copy' });
    expect(buttons).toHaveLength(3);
    buttons.forEach((button) => fireEvent.click(button));
    expect(onCopy.mock.calls.map(([value]) => value)).toEqual([
      'https://sub.example/abc',
      '[{"remarks":"Final"}]',
      'eyJpZCI6IngifQ==',
    ]);
  });
});
