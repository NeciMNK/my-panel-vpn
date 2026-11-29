import { Fragment, useMemo, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Typography } from 'antd';
import { CopyOutlined } from '@ant-design/icons';

import { parseGuide, type GuideInline } from './guideMarkdown';

export interface SubRoutingExports {
  v2rayngRules?: string;
  v2raytunProfile?: string;
}

interface SubGuideTabProps {
  guide: string;
  exports: SubRoutingExports | null;
  onCopy: (value: string) => void;
}

function renderInline(nodes: GuideInline[]): ReactNode[] {
  return nodes.map((node, idx) => {
    switch (node.type) {
      case 'text':
        return <Fragment key={idx}>{node.text}</Fragment>;
      case 'code':
        return <code key={idx}>{node.text}</code>;
      case 'strong':
        return <strong key={idx}>{renderInline(node.children)}</strong>;
      case 'em':
        return <em key={idx}>{renderInline(node.children)}</em>;
      case 'link':
        return (
          <a key={idx} href={node.href} target="_blank" rel="noopener noreferrer">
            {renderInline(node.children)}
          </a>
        );
    }
  });
}

function CopyBlock({ text, onCopy }: { text: string; onCopy: (value: string) => void }) {
  const { t } = useTranslation();
  return (
    <div className="sub-guide-code">
      <pre dir="ltr">
        <code>{text}</code>
      </pre>
      <Button
        size="small"
        className="sub-guide-copy"
        icon={<CopyOutlined aria-hidden />}
        aria-label={t('copy')}
        title={t('copy')}
        onClick={() => onCopy(text)}
      />
    </div>
  );
}

export default function SubGuideTab({ guide, exports, onCopy }: SubGuideTabProps) {
  const { t } = useTranslation();
  const blocks = useMemo(() => parseGuide(guide), [guide]);
  const exportRows = [
    { label: t('subscription.v2rayngRules'), text: exports?.v2rayngRules ?? '' },
    { label: t('subscription.v2raytunProfile'), text: exports?.v2raytunProfile ?? '' },
  ].filter((row) => row.text);

  return (
    <div className="sub-guide" dir="auto">
      {blocks.map((block, idx) => {
        switch (block.type) {
          case 'heading': {
            const Tag = `h${Math.min(block.level + 1, 5)}` as 'h2' | 'h3' | 'h4' | 'h5';
            return <Tag key={idx}>{renderInline(block.children)}</Tag>;
          }
          case 'paragraph':
            return <p key={idx}>{renderInline(block.children)}</p>;
          case 'list': {
            const List = block.ordered ? 'ol' : 'ul';
            return (
              <List key={idx}>
                {block.items.map((item, itemIdx) => (
                  <li key={itemIdx}>{renderInline(item)}</li>
                ))}
              </List>
            );
          }
          case 'code':
            return <CopyBlock key={idx} text={block.text} onCopy={onCopy} />;
        }
      })}
      {exportRows.length > 0 && (
        <section className="sub-guide-exports">
          <h3>{t('subscription.routingExports')}</h3>
          <Typography.Paragraph type="secondary">
            {t('subscription.routingExportsHint')}
          </Typography.Paragraph>
          {exportRows.map((row) => (
            <Fragment key={row.label}>
              <h4>{row.label}</h4>
              <CopyBlock text={row.text} onCopy={onCopy} />
            </Fragment>
          ))}
        </section>
      )}
    </div>
  );
}
