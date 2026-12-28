/*
Copyright (C) 2025 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

import React from 'react';
import {
  Modal,
  Button,
  Input,
  Table,
  Tag,
  Typography,
  Select,
  Switch,
  Banner,
} from '@douyinfe/semi-ui';
import { IconSearch, IconInfoCircle } from '@douyinfe/semi-icons';
import { Settings } from 'lucide-react';
import { copy, showError, showInfo, showSuccess } from '../../../../helpers';
import { MODEL_TABLE_PAGE_SIZE } from '../../../../constants';
import {
  getChannelTestEndpoints,
  channelTestSupportsStream,
} from '../../../../helpers/channelTestEndpoints';
import { formatChannelTestRateLimit } from '../../../../helpers/channelTestRateLimit';

const ModelTestModal = ({
  showModelTestModal,
  currentTestChannel,
  handleCloseModal,
  isBatchTesting,
  batchTestModels,
  modelSearchKeyword,
  setModelSearchKeyword,
  selectedModelKeys,
  setSelectedModelKeys,
  modelTestResults,
  testingModels,
  testChannel,
  modelTablePage,
  setModelTablePage,
  selectedEndpointType,
  setSelectedEndpointType,
  isStreamTest,
  setIsStreamTest,
  allSelectingRef,
  isMobile,
  t,
}) => {
  const hasChannel = Boolean(currentTestChannel);
  const channelType = Number(
    currentTestChannel?.type ?? currentTestChannel?.channel_type,
  );
  const endpointTypeOptions = getChannelTestEndpoints(t);
  const streamToggleDisabled = !channelTestSupportsStream(
    channelType,
    selectedEndpointType,
  );

  React.useEffect(() => {
    if (streamToggleDisabled && isStreamTest) setIsStreamTest(false);
  }, [streamToggleDisabled, isStreamTest, setIsStreamTest]);

  React.useEffect(() => {
    const available = getChannelTestEndpoints((key) => key);
    if (
      !available.some((endpoint) => endpoint.value === selectedEndpointType)
    ) {
      setSelectedEndpointType('');
    }
  }, [selectedEndpointType, setSelectedEndpointType]);

  const filteredModels = hasChannel
    ? currentTestChannel.models
        .split(',')
        .filter((model) =>
          model.toLowerCase().includes(modelSearchKeyword.toLowerCase()),
        )
    : [];
  const handleCopySelected = () => {
    if (selectedModelKeys.length === 0) {
      showError(t('请先选择模型！'));
      return;
    }
    copy(selectedModelKeys.join(',')).then((ok) => {
      if (ok) {
        showSuccess(
          t('已复制 ${count} 个模型').replace(
            '${count}',
            selectedModelKeys.length,
          ),
        );
      } else {
        showError(t('复制失败，请手动复制'));
      }
    });
  };

  const handleSelectSuccess = () => {
    if (!currentTestChannel) return;
    const successKeys = currentTestChannel.models
      .split(',')
      .filter((m) => m.toLowerCase().includes(modelSearchKeyword.toLowerCase()))
      .filter((m) => {
        const result = modelTestResults[`${currentTestChannel.id}-${m}`];
        return result && result.success;
      });
    if (successKeys.length === 0) {
      showInfo(t('暂无成功模型'));
    }
    setSelectedModelKeys(successKeys);
  };

  const columns = [
    {
      title: t('模型名称'),
      dataIndex: 'model',
      render: (text) => (
        <div className='flex items-center'>
          <Typography.Text strong>{text}</Typography.Text>
        </div>
      ),
    },
    {
      title: isMobile ? t('模型名称') : t('状态'),
      dataIndex: 'status',
      render: (text, record) => {
        const testResult =
          modelTestResults[`${currentTestChannel.id}-${record.model}`];
        const isTesting = testingModels.has(record.model);
        const modelLabel = isMobile ? (
          <Typography.Text strong className='break-all'>
            {record.model}
          </Typography.Text>
        ) : null;

        if (isTesting) {
          return (
            <div className='flex flex-col items-start gap-1'>
              {modelLabel}
              <Tag color='blue' shape='circle'>
                {t('测试中')}
              </Tag>
            </div>
          );
        }

        if (!testResult) {
          return (
            <div className='flex flex-col items-start gap-1'>
              {modelLabel}
              <Tag color='grey' shape='circle'>
                {t('未开始')}
              </Tag>
            </div>
          );
        }

        const rateLimitTier = testResult.rateLimit?.tier;
        const rateLimit = formatChannelTestRateLimit(testResult.rateLimit, t);

        return (
          <div className='flex flex-col gap-1'>
            {modelLabel}
            <div className='flex flex-wrap items-center gap-2'>
              <Tag color={testResult.success ? 'green' : 'red'} shape='circle'>
                {testResult.success ? t('成功') : t('失败')}
              </Tag>
              {testResult.success && (
                <Typography.Text type='tertiary'>
                  {t('请求时长: ${time}s').replace(
                    '${time}',
                    testResult.time.toFixed(2),
                  )}
                </Typography.Text>
              )}
            </div>
            {testResult.success && (
              <Typography.Text
                type='tertiary'
                size='small'
                className='break-all'
                style={{ maxWidth: '400px' }}
              >
                {t('上游模型：{{model}}', {
                  model: testResult.upstreamModel || t('上游未返回'),
                })}
              </Typography.Text>
            )}
            {testResult.success && rateLimitTier && (
              <Typography.Text type='tertiary' size='small'>
                {t('付费层级: ${tier}').replace('${tier}', rateLimitTier)}
              </Typography.Text>
            )}
            {testResult.success && testResult.usage && (
              <Typography.Text type='tertiary' size='small'>
                {testResult.usage.credits != null
                  ? `${testResult.usage.credits} credits`
                  : t('用量：输入 {{input}}，输出 {{output}} token', {
                      input: testResult.usage.prompt_tokens,
                      output: testResult.usage.completion_tokens,
                    })}
              </Typography.Text>
            )}
            {testResult.success && testResult.responseSummary && (
              <Typography.Text type='tertiary' size='small'>
                {t('音频响应：{{type}}，{{bytes}} 字节', {
                  type: testResult.responseSummary.content_type,
                  bytes: testResult.responseSummary.bytes,
                })}
              </Typography.Text>
            )}
            <Typography.Text
              type='tertiary'
              size='small'
              className='break-words'
              style={{ maxWidth: '400px' }}
            >
              {rateLimit.limits}
            </Typography.Text>
            {rateLimit.remaining && (
              <Typography.Text
                type='tertiary'
                size='small'
                className='break-words'
                style={{ maxWidth: '400px' }}
              >
                {rateLimit.remaining}
              </Typography.Text>
            )}
            {!testResult.success && testResult.message && (
              <div className='flex flex-col gap-1'>
                <Typography.Text
                  type='danger'
                  size='small'
                  className='break-all'
                  style={{ maxWidth: '400px', fontSize: '12px' }}
                >
                  {testResult.message}
                </Typography.Text>
                {testResult.errorCode === 'model_price_error' && (
                  <Button
                    size='small'
                    theme='light'
                    type='warning'
                    icon={<Settings size={12} />}
                    onClick={() =>
                      window.open('/console/setting?tab=ratio', '_blank')
                    }
                    style={{ width: 'fit-content' }}
                  >
                    {t('前往设置')}
                  </Button>
                )}
              </div>
            )}
          </div>
        );
      },
    },
    {
      title: '',
      dataIndex: 'operate',
      width: isMobile ? 64 : undefined,
      render: (text, record) => {
        const isTesting = testingModels.has(record.model);
        return (
          <Button
            type='tertiary'
            onClick={() =>
              testChannel(
                currentTestChannel,
                record.model,
                selectedEndpointType,
                isStreamTest,
              )
            }
            loading={isTesting}
            size='small'
          >
            {t('测试')}
          </Button>
        );
      },
    },
  ];

  const dataSource = (() => {
    if (!hasChannel) return [];
    const start = (modelTablePage - 1) * MODEL_TABLE_PAGE_SIZE;
    const end = start + MODEL_TABLE_PAGE_SIZE;
    return filteredModels.slice(start, end).map((model) => ({
      model,
      key: model,
    }));
  })();

  return (
    <Modal
      title={
        hasChannel ? (
          <div className='flex flex-col gap-2 w-full'>
            <div className='flex items-center gap-2'>
              <Typography.Text
                strong
                className='!text-[var(--semi-color-text-0)] !text-base'
              >
                {currentTestChannel.name} {t('渠道的模型测试')}
              </Typography.Text>
              <Typography.Text type='tertiary' size='small'>
                {t('共')} {currentTestChannel.models.split(',').length}{' '}
                {t('个模型')}
              </Typography.Text>
            </div>
          </div>
        ) : null
      }
      visible={showModelTestModal}
      onCancel={handleCloseModal}
      footer={
        hasChannel ? (
          <div className='flex justify-end'>
            {isBatchTesting ? (
              <Button type='danger' onClick={handleCloseModal}>
                {t('停止测试')}
              </Button>
            ) : (
              <Button type='tertiary' onClick={handleCloseModal}>
                {t('取消')}
              </Button>
            )}
            <Button
              onClick={batchTestModels}
              loading={isBatchTesting}
              disabled={isBatchTesting}
            >
              {isBatchTesting
                ? t('测试中...')
                : t('批量测试${count}个模型').replace(
                    '${count}',
                    filteredModels.length,
                  )}
            </Button>
          </div>
        ) : null
      }
      maskClosable={!isBatchTesting}
      className='!rounded-lg'
      size={isMobile ? 'full-width' : 'large'}
    >
      {hasChannel && (
        <div className='model-test-scroll'>
          {/* Endpoint toolbar */}
          <div className='flex flex-col sm:flex-row sm:items-center gap-2 w-full mb-2'>
            <div className='flex items-center gap-2 flex-1 min-w-0'>
              <Typography.Text strong className='shrink-0'>
                {t('端点类型')}:
              </Typography.Text>
              <Select
                value={selectedEndpointType}
                onChange={setSelectedEndpointType}
                optionList={endpointTypeOptions}
                className='!w-full min-w-0'
                placeholder={t('选择端点类型')}
              />
            </div>
            <div className='flex items-center justify-between sm:justify-end gap-2 shrink-0'>
              <Typography.Text strong className='shrink-0'>
                {t('流式')}:
              </Typography.Text>
              <Switch
                checked={isStreamTest}
                onChange={setIsStreamTest}
                size='small'
                disabled={streamToggleDisabled}
                aria-label={t('流式')}
              />
            </div>
          </div>

          <Banner
            type='info'
            closeIcon={null}
            icon={<IconInfoCircle />}
            className='!rounded-lg mb-2'
            description={
              selectedEndpointType === 'openai-decisions' &&
              ![20, 24, 71, 77].includes(channelType)
                ? t(
                    'Decisions 使用独立定价项：模型名后加 -openai-decisions，请先在定价设置中配置。',
                  )
                : t('测试使用所选端点；流式开关仅对支持流式测试的端点生效。')
            }
          />

          {/* 搜索与操作按钮 */}
          <div className='flex flex-col sm:flex-row sm:items-center gap-2 w-full mb-2'>
            <Input
              placeholder={t('搜索模型...')}
              value={modelSearchKeyword}
              onChange={(v) => {
                setModelSearchKeyword(v);
                setModelTablePage(1);
              }}
              className='!w-full sm:!flex-1'
              prefix={<IconSearch />}
              showClear
            />

            <div className='flex items-center justify-end gap-2'>
              <Button onClick={handleCopySelected}>{t('复制已选')}</Button>
              <Button type='tertiary' onClick={handleSelectSuccess}>
                {t('选择成功')}
              </Button>
            </div>
          </div>

          <Table
            columns={columns.filter(
              (column) => !isMobile || column.dataIndex !== 'model',
            )}
            dataSource={dataSource}
            rowSelection={{
              selectedRowKeys: selectedModelKeys,
              onChange: (keys) => {
                if (allSelectingRef.current) {
                  allSelectingRef.current = false;
                  return;
                }
                setSelectedModelKeys(keys);
              },
              onSelectAll: (checked) => {
                allSelectingRef.current = true;
                setSelectedModelKeys(checked ? filteredModels : []);
              },
            }}
            pagination={{
              currentPage: modelTablePage,
              pageSize: MODEL_TABLE_PAGE_SIZE,
              total: filteredModels.length,
              showSizeChanger: false,
              onPageChange: (page) => setModelTablePage(page),
            }}
          />
        </div>
      )}
    </Modal>
  );
};

export default ModelTestModal;
