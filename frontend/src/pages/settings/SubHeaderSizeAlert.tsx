import { useTranslation } from 'react-i18next';
import { Alert } from 'antd';

import type { AllSetting } from '@/models/setting';
import {
  estimateSubHeaderBytes,
  happPerAppListTooLong,
  SUB_HEADER_LIMIT,
  type SubHeaderClient,
} from './subHeaderSize';

interface SubHeaderSizeAlertProps {
  allSetting: AllSetting;
  client: SubHeaderClient;
}

export default function SubHeaderSizeAlert({ allSetting, client }: SubHeaderSizeAlertProps) {
  const { t } = useTranslation();
  const bytes = estimateSubHeaderBytes(allSetting, client);
  const jsonNote = client === 'happ' && happPerAppListTooLong(allSetting);
  return (
    <>
      {bytes > SUB_HEADER_LIMIT && (
        <Alert
          type="warning"
          showIcon
          style={{ margin: '12px 20px' }}
          title={t('pages.settings.subHeaderSizeWarning', {
            client: client === 'happ' ? 'Happ' : 'INCY',
            size: (bytes / 1024).toFixed(1),
          })}
        />
      )}
      {jsonNote && (
        <Alert
          type="info"
          showIcon
          style={{ margin: '12px 20px' }}
          title={t('pages.settings.subHappPerAppJsonNote')}
        />
      )}
    </>
  );
}
