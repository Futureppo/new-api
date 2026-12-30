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

import React, { useEffect, useState, useRef, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import {
  API,
  showError,
  showInfo,
  showSuccess,
  isRoot,
  verifyJSON,
} from '../../../../helpers';
import { useIsMobile } from '../../../../hooks/common/useIsMobile';
import { collapseClineMappedModels } from '../../../../hooks/channels/upstreamUpdateUtils';
import { CHANNEL_OPTIONS, MODEL_FETCHABLE_CHANNEL_TYPES, isManualModelFetchSupported } from '../../../../constants';
import {
  SideSheet,
  Space,
  Spin,
  Button,
  Typography,
  Checkbox,
  Banner,
  Modal,
  ImagePreview,
  Card,
  Tag,
  Avatar,
  Form,
  Row,
  Col,
  Highlight,
  Input,
  Tooltip,
  Dropdown,
} from '@douyinfe/semi-ui';
import {
  getChannelModels,
  copy,
  getChannelIcon,
  getModelCategories,
  selectFilter,
} from '../../../../helpers';
import ModelSelectModal from './ModelSelectModal';
import AzureDiscoveryFields, { AzureModelDiscoveryStatus } from './AzureDiscoveryFields';
import { useAzureDiscovery } from '../../../../hooks/channels/useAzureDiscovery';
import {
  applyAzureDiscoveryResult,
  azureConnectionDraft,
  getAzureDiscoveryModelConfig,
} from '../../../../hooks/channels/azureDiscovery';
import SingleModelSelectModal from './SingleModelSelectModal';
import OllamaModelModal from './OllamaModelModal';
import CodexOAuthModal from './CodexOAuthModal';
import ParamOverrideEditorModal from './ParamOverrideEditorModal';
import JSONEditor from '../../../common/ui/JSONEditor';
import { parseStringMap } from '../../../../helpers/stringMap';
import SecureVerificationModal from '../../../common/modals/SecureVerificationModal';
import StatusCodeRiskGuardModal from './StatusCodeRiskGuardModal';
import ChannelKeyDisplay from '../../../common/ui/ChannelKeyDisplay';
import { useSecureVerification } from '../../../../hooks/common/useSecureVerification';
import { parseChannelConnectionString } from '../../../../helpers/token';
import { createApiCalls } from '../../../../services/secureVerification';
import {
  collectInvalidStatusCodeEntries,
  collectNewDisallowedStatusCodeRedirects,
} from './statusCodeRiskGuard';
import {
  IconSave,
  IconClose,
  IconServer,
  IconCode,
  IconCopy,
  IconGlobe,
  IconBolt,
  IconSearch,
  IconChevronDown,
} from '@douyinfe/semi-icons';

const { Text, Title } = Typography;

const MODEL_MAPPING_EXAMPLE = {
  'gpt-3.5-turbo': 'gpt-3.5-turbo-0125',
};

const STATUS_CODE_MAPPING_EXAMPLE = {
  400: '500',
};

const REGION_EXAMPLE = {
  default: 'global',
  'gemini-1.5-pro-002': 'europe-west2',
  'gemini-1.5-flash-002': 'europe-west2',
  'claude-3-5-sonnet-20240620': 'europe-west1',
};
const UPSTREAM_DETECTED_MODEL_PREVIEW_LIMIT = 8;

const PARAM_OVERRIDE_LEGACY_TEMPLATE = {
  temperature: 0,
};

const PARAM_OVERRIDE_OPERATIONS_TEMPLATE = {
  operations: [
    {
      path: 'temperature',
      mode: 'set',
      value: 0.7,
      conditions: [
        {
          path: 'model',
          mode: 'prefix',
          value: 'openai/',
        },
      ],
      logic: 'AND',
    },
  ],
};

const DEPRECATED_DOUBAO_CODING_PLAN_BASE_URL = 'doubao-coding-plan';
const VERTEX_CHANNEL_TYPE = 41;
const GCP_CHANNEL_TYPE = 60;
const MISTRAL_CONSOLE_CHANNEL_TYPE = 65;
const MODAL_CHANNEL_TYPE = 69;

const KILO_CHANNEL_TYPE = 70;
const TYPESAFE_CHANNEL_TYPE = 71;
const TAVILY_CHANNEL_TYPE = 80;
const MIMO_CHANNEL_TYPE = 72;
const CLINE_CHANNEL_TYPE = 73;
const XFYUN_MAAS_CHANNEL_TYPE = 74;
const isSelfHostedChannel = (type) => [75, 76].includes(Number(type));
const MIMO_TEST_MODEL = 'mimo-v2.6-pro-ultraspeed';
const QIANWEN_CHANNEL_TYPE = 77;
const QIANWEN_TEST_MODEL = 'qwen3.7-plus';
const BILIBILI_CHANNEL_TYPE = 78;
const BILIBILI_TEST_MODEL = 'Index-Translate-35B-A3B';
const BILIBILI_WEB_CHANNEL_TYPE = 79;
const BILIBILI_WEB_TEST_MODEL = 'index-mt-9b-syllable';
const isKeyOptionalChannel = (type) =>
  isSelfHostedChannel(type) ||
  [BILIBILI_CHANNEL_TYPE, BILIBILI_WEB_CHANNEL_TYPE].includes(Number(type));

const isVertexChannel = (type) => Number(type) === VERTEX_CHANNEL_TYPE;
const isServiceAccountChannel = (type) =>
  isVertexChannel(type) || Number(type) === GCP_CHANNEL_TYPE;
const getServiceAccountKeyType = (type, keyType) =>
  isVertexChannel(type) ? keyType || 'json' : 'json';

function type2secretPrompt(type) {
  // inputs.type === 15 ? '按照如下格式输入：APIKey|SecretKey' : (inputs.type === 18 ? '按照如下格式输入：APPID|APISecret|APIKey' : '请输入渠道对应的鉴权密钥')
  switch (type) {
    case TAVILY_CHANNEL_TYPE:
      return 'Tavily API Key (tvly-...)';
    case 75:
    case 76:
    case BILIBILI_CHANNEL_TYPE:
    case BILIBILI_WEB_CHANNEL_TYPE:
      return '上游 API Key（可选）';
    case 15:
      return '按照如下格式输入：APIKey|SecretKey';
    case 18:
      return '按照如下格式输入：APPID|APISecret|APIKey';
    case 22:
      return '按照如下格式输入：APIKey-AppId，例如：fastgpt-0sp2gtvfdgyi4k30jwlgwf1i-64f335d84283f05518e9e041';
    case 23:
      return '按照如下格式输入：AppId|SecretId|SecretKey';
    case 33:
      return '按照如下格式输入：Ak|Sk|Region';
    case 45:
      return '请输入渠道对应的鉴权密钥, 豆包语音输入：AppId|AccessToken';
    case 50:
      return '按照如下格式输入: AccessKey|SecretKey, 如果上游是New API，则直接输ApiKey';
    case 51:
      return '按照如下格式输入: AccessKey|SecretAccessKey';
    case 57:
      return '请输入 JSON 格式的 OAuth 凭据（必须包含 access_token 和 account_id）';
    case 65:
      return '请输入完整 Cookie 请求头值；批量创建时也可每行仅填一个 ory_session 值（不包含 Cookie: 前缀）';
    case MODAL_CHANNEL_TYPE:
      return '请输入 MODAL_PROXY_TOKEN_ID.MODAL_PROXY_TOKEN_SECRET';
    case KILO_CHANNEL_TYPE:
      return '请输入 Kilo API Key；匿名模式无需密钥';
    default:
      return '请输入渠道对应的鉴权密钥';
  }
}

const EditChannelModal = (props) => {
  const { t } = useTranslation();
  const channelId = props.editingChannel.id;
  const isEdit = channelId !== undefined;
  const [loading, setLoading] = useState(isEdit);
  const isMobile = useIsMobile();
  const handleCancel = () => {
    props.handleClose();
  };
  const originInputs = {
    name: '',
    type: 1,
    key: '',
    openai_organization: '',
    max_input_tokens: 0,
    base_url: '',
    other: '',
    model_mapping: '',
    model_mapping_full_enabled: false,
    keyword_redirect_enabled: false,
    keyword_redirect_rules: '',
    param_override: '',
    status_code_mapping: '',
    models: [],
    auto_ban: 1,
    test_model: '',
    groups: ['default'],
    priority: 0,
    weight: 0,
    retry_times: null,
    daily_success_limit: 0,
    rpm_protection_enabled: false,
    rpm_limit: 1000,
    rpm_protection_threshold_percent: 60,
    rpm_ramp_minutes: 5,
    tag: '',
    multi_key_mode: 'random',
    // 渠道额外设置的默认值
    force_format: false,
    thinking_to_content: false,
    show_error_details: false,
    stream_only: false,
    proxy: '',
    pass_through_body_enabled: false,
    system_prompt: '',
    system_prompt_override: false,
    settings: '',
    azure_resource_id: '',
    azure_region: '',
    azure_region_source: '',
    azure_auto_model_mapping: true,
    // 仅 Vertex: 密钥格式（存入 settings.vertex_key_type）
    vertex_key_type: 'json',
    // 仅 AWS: 密钥格式和区域（存入 settings.aws_key_type 和 settings.aws_region）
    aws_key_type: 'ak_sk',
    // 企业账户设置
    is_enterprise_account: false,
    // 字段透传控制默认值
    allow_service_tier: false,
    disable_store: false, // false = 允许透传（默认开启）
    allow_safety_identifier: false,
    allow_include_obfuscation: false,
    remove_gif_images_enabled: true,
    mistral_console_code_interpreter_enabled: false,
    mistral_console_image_generation_enabled: false,
    mistral_console_web_search_enabled: false,
    opencode_client_headers_enabled: true,
    opencode_auto_sync_free_models_enabled: false,
    conversation_log_enabled: false,
    allow_inference_geo: false,
    allow_speed: false,
    claude_beta_query: false,
    xai_codex_compatibility_enabled: false,
    custom_model_list_url: '',
    modal_keepalive_enabled: false,
    modal_keepalive_interval_seconds: 30,
    openrouter_auto_sync_free_and_alpha_models_enabled: false,
    openrouter_free_model_name_simplification_enabled: false,
    clear_key: false,
    kilo_anonymous_enabled: false,
    kilo_auto_sync_free_models_enabled: false,
    kilo_free_model_name_simplification_enabled: false,
    cline_auto_sync_free_models_enabled: true,
    upstream_model_update_check_enabled: false,
    upstream_model_update_auto_sync_enabled: false,
    upstream_model_update_last_check_time: 0,
    upstream_model_update_last_detected_models: [],
    upstream_model_update_ignored_models: '',
  };
  const [batch, setBatch] = useState(false);
  const [multiToSingle, setMultiToSingle] = useState(false);
  const [multiKeyMode, setMultiKeyMode] = useState('random');
  const [autoBan, setAutoBan] = useState(true);
  const [inputs, setInputs] = useState(originInputs);
  const isKiloAnonymous =
    inputs.type === KILO_CHANNEL_TYPE && inputs.kilo_anonymous_enabled;
  const isManagedFreeSync =
    (inputs.type === 63 && inputs.opencode_auto_sync_free_models_enabled) ||
    (inputs.type === CLINE_CHANNEL_TYPE &&
      inputs.cline_auto_sync_free_models_enabled !== false) ||
    (inputs.type === 20 &&
      inputs.openrouter_auto_sync_free_and_alpha_models_enabled) ||
    (inputs.type === KILO_CHANNEL_TYPE &&
      inputs.kilo_auto_sync_free_models_enabled);
  const [originModelOptions, setOriginModelOptions] = useState([]);
  const [modelOptions, setModelOptions] = useState([]);
  const [groupOptions, setGroupOptions] = useState([]);
  const [basicModels, setBasicModels] = useState([]);
  const [fullModels, setFullModels] = useState([]);
  const [modelGroups, setModelGroups] = useState([]);
  const [customModel, setCustomModel] = useState('');
  const [modelSearchValue, setModelSearchValue] = useState('');
  const [modalImageUrl, setModalImageUrl] = useState('');
  const [isModalOpenurl, setIsModalOpenurl] = useState(false);
  const [modelModalVisible, setModelModalVisible] = useState(false);
  const [fetchedModels, setFetchedModels] = useState([]);
  const [savedAzureDraft, setSavedAzureDraft] = useState(null);
  const channelLoadRequestRef = useRef(0);
  const azureDiscovery = useAzureDiscovery({
    visible: props.visible,
    channelId,
    inputs,
    savedDraft: savedAzureDraft,
    canOverride: isRoot(),
    onResult: (result, target) => {
      if (target !== 'region' && !result.model_error) {
        setFetchedModels(getAzureDiscoveryModelConfig(inputs, result).models);
      }
      setInputs((current) => applyAzureDiscoveryResult(current, result, target));
    },
  });
  const [modelMappingValueModalVisible, setModelMappingValueModalVisible] =
    useState(false);
  const [modelMappingValueModalModels, setModelMappingValueModalModels] =
    useState([]);
  const [modelMappingValueKey, setModelMappingValueKey] = useState('');
  const [modelMappingValueSelected, setModelMappingValueSelected] =
    useState('');
  const [ollamaModalVisible, setOllamaModalVisible] = useState(false);
  const formApiRef = useRef(null);
  const [vertexKeys, setVertexKeys] = useState([]);
  const [vertexFileList, setVertexFileList] = useState([]);
  const vertexErroredNames = useRef(new Set()); // 避免重复报错
  const [isMultiKeyChannel, setIsMultiKeyChannel] = useState(false);
  const [channelSearchValue, setChannelSearchValue] = useState('');
  const [useManualInput, setUseManualInput] = useState(false); // 是否使用手动输入模式
  const [keyMode, setKeyMode] = useState('append'); // 密钥模式：replace（覆盖）或 append（追加）
  const [isEnterpriseAccount, setIsEnterpriseAccount] = useState(false); // 是否为企业账户
  const [doubaoApiEditUnlocked, setDoubaoApiEditUnlocked] = useState(false); // 豆包渠道自定义 API 地址隐藏入口
  const redirectModelList = useMemo(() => {
    const mapping = inputs.model_mapping;
    if (typeof mapping !== 'string') return [];
    const trimmed = mapping.trim();
    if (!trimmed) return [];
    try {
      const parsed = JSON.parse(trimmed);
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        return [];
      }
      const values = Object.values(parsed)
        .map((value) => (typeof value === 'string' ? value.trim() : undefined))
        .filter((value) => value);
      return Array.from(new Set(values));
    } catch (error) {
      return [];
    }
  }, [inputs.model_mapping]);
  const upstreamDetectedModels = useMemo(
    () =>
      Array.from(
        new Set(
          (inputs.upstream_model_update_last_detected_models || [])
            .map((model) => String(model || '').trim())
            .filter(Boolean),
        ),
      ),
    [inputs.upstream_model_update_last_detected_models],
  );
  const upstreamDetectedModelsPreview = useMemo(
    () => upstreamDetectedModels.slice(0, UPSTREAM_DETECTED_MODEL_PREVIEW_LIMIT),
    [upstreamDetectedModels],
  );
  const upstreamDetectedModelsOmittedCount =
    upstreamDetectedModels.length - upstreamDetectedModelsPreview.length;
  const modelSearchMatchedCount = useMemo(() => {
    const keyword = modelSearchValue.trim();
    if (!keyword) {
      return modelOptions.length;
    }
    return modelOptions.reduce(
      (count, option) => count + (selectFilter(keyword, option) ? 1 : 0),
      0,
    );
  }, [modelOptions, modelSearchValue]);
  const modelSearchHintText = useMemo(() => {
    const keyword = modelSearchValue.trim();
    if (!keyword || modelSearchMatchedCount !== 0) {
      return '';
    }
    return t('未匹配到模型，按回车键可将「{{name}}」作为自定义模型名添加', {
      name: keyword,
    });
  }, [modelSearchMatchedCount, modelSearchValue, t]);
  const paramOverrideMeta = useMemo(() => {
    const raw =
      typeof inputs.param_override === 'string'
        ? inputs.param_override.trim()
        : '';
    if (!raw) {
      return {
        tagLabel: t('不更改'),
        tagColor: 'grey',
        preview: t(
          '此项可选，用于覆盖请求参数。不支持覆盖 stream 参数',
        ),
      };
    }
    if (!verifyJSON(raw)) {
      return {
        tagLabel: t('JSON格式错误'),
        tagColor: 'red',
        preview: raw,
      };
    }
    try {
      const parsed = JSON.parse(raw);
      const pretty = JSON.stringify(parsed, null, 2);
      if (
        parsed &&
        typeof parsed === 'object' &&
        !Array.isArray(parsed) &&
        Array.isArray(parsed.operations)
      ) {
        return {
          tagLabel: `${t('新格式模板')} (${parsed.operations.length})`,
          tagColor: 'cyan',
          preview: pretty,
        };
      }
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        return {
          tagLabel: `${t('旧格式模板')} (${Object.keys(parsed).length})`,
          tagColor: 'blue',
          preview: pretty,
        };
      }
      return {
        tagLabel: t('自定义 JSON'),
        tagColor: 'orange',
        preview: pretty,
      };
    } catch (error) {
      return {
        tagLabel: t('JSON格式错误'),
        tagColor: 'red',
        preview: raw,
      };
    }
  }, [inputs.param_override, t]);
  const [isIonetChannel, setIsIonetChannel] = useState(false);
  const [ionetMetadata, setIonetMetadata] = useState(null);
  const [codexOAuthModalVisible, setCodexOAuthModalVisible] = useState(false);
  const [codexCredentialRefreshing, setCodexCredentialRefreshing] =
    useState(false);
  const [paramOverrideEditorVisible, setParamOverrideEditorVisible] =
    useState(false);

  // 密钥显示状态
  const [keyDisplayState, setKeyDisplayState] = useState({
    showModal: false,
    keyData: '',
  });

  // 专门的2FA验证状态（用于TwoFactorAuthModal）
  const [show2FAVerifyModal, setShow2FAVerifyModal] = useState(false);
  const [verifyCode, setVerifyCode] = useState('');

  useEffect(() => {
    if (!isEdit) {
      setIsIonetChannel(false);
      setIonetMetadata(null);
    }
  }, [isEdit]);

  const handleOpenIonetDeployment = () => {
    if (!ionetMetadata?.deployment_id) {
      return;
    }
    const targetUrl = `/console/deployment?deployment_id=${ionetMetadata.deployment_id}`;
    window.open(targetUrl, '_blank', 'noopener');
  };
  const [verifyLoading, setVerifyLoading] = useState(false);
  const statusCodeRiskConfirmResolverRef = useRef(null);
  const [statusCodeRiskConfirmVisible, setStatusCodeRiskConfirmVisible] =
    useState(false);
  const [statusCodeRiskDetailItems, setStatusCodeRiskDetailItems] = useState(
    [],
  );

  // 剪贴板连接信息自动检测
  const [clipboardConfig, setClipboardConfig] = useState(null);

  const formContainerRef = useRef(null);
  const doubaoApiClickCountRef = useRef(0);
  const initialBaseUrlRef = useRef('');
  const initialModelsRef = useRef([]);
  const initialModelMappingRef = useRef('');
  const initialStatusCodeMappingRef = useRef('');
  const doubaoCodingPlanDeprecationMessage =
    'Doubao Coding Plan 不再允许新增。根据火山方舟文档，Coding 套餐额度仅适用于 AI Coding 产品内调用，不适用于单独 API 调用；在非 AI Coding 产品中使用对应的 Base URL 和 API Key 可能被视为违规，并可能导致订阅停用或账号封禁。';
  const canKeepDeprecatedDoubaoCodingPlan =
    initialBaseUrlRef.current === DEPRECATED_DOUBAO_CODING_PLAN_BASE_URL;
  const doubaoCodingPlanOptionLabel = (
    <Tooltip content={doubaoCodingPlanDeprecationMessage} position='left'>
      <span className='inline-flex items-center gap-2'>
        <span>Doubao Coding Plan</span>
      </span>
    </Tooltip>
  );

  // 2FA状态更新辅助函数
  const updateTwoFAState = (updates) => {
    setTwoFAState((prev) => ({ ...prev, ...updates }));
  };
  // 使用通用安全验证 Hook
  const {
    isModalVisible,
    verificationMethods,
    verificationState,
    withVerification,
    executeVerification,
    cancelVerification,
    setVerificationCode,
    switchVerificationMethod,
  } = useSecureVerification({
    onSuccess: (result) => {
      // 验证成功后显示密钥
      console.log('Verification success, result:', result);
      if (result && result.success && result.data?.key) {
        showSuccess(t('密钥获取成功'));
        setKeyDisplayState({
          showModal: true,
          keyData: result.data.key,
        });
      } else if (result && result.key) {
        // 直接返回了 key（没有包装在 data 中）
        showSuccess(t('密钥获取成功'));
        setKeyDisplayState({
          showModal: true,
          keyData: result.key,
        });
      }
    },
  });

  // 重置密钥显示状态
  const resetKeyDisplayState = () => {
    setKeyDisplayState({
      showModal: false,
      keyData: '',
    });
  };

  // 重置2FA验证状态
  const reset2FAVerifyState = () => {
    setShow2FAVerifyModal(false);
    setVerifyCode('');
    setVerifyLoading(false);
  };

  const handleApiConfigSecretClick = () => {
    if (inputs.type !== 45) return;
    const next = doubaoApiClickCountRef.current + 1;
    doubaoApiClickCountRef.current = next;
    if (next >= 10) {
      setDoubaoApiEditUnlocked((unlocked) => {
        if (!unlocked) {
          showInfo(t('已解锁豆包自定义 API 地址编辑'));
        }
        return true;
      });
    }
  };

  // 渠道额外设置状态
  const [channelSettings, setChannelSettings] = useState({
    force_format: false,
    thinking_to_content: false,
    model_mapping_full_enabled: false,
    show_error_details: false,
    stream_only: false,
    proxy: '',
    pass_through_body_enabled: false,
    system_prompt: '',
  });
  const showApiConfigCard = true; // 控制是否显示 API 配置卡片
  const getInitValues = () => ({ ...originInputs });

  // 处理渠道额外设置的更新
  const handleChannelSettingsChange = (key, value) => {
    // 更新内部状态
    setChannelSettings((prev) => ({ ...prev, [key]: value }));

    // 同步更新到表单字段
    if (formApiRef.current) {
      formApiRef.current.setValue(key, value);
    }

    // 同步更新inputs状态
    setInputs((prev) => ({ ...prev, [key]: value }));

    // 生成setting JSON并更新
    const newSettings = { ...channelSettings, [key]: value };
    const settingsJson = JSON.stringify(newSettings);
    handleInputChange('setting', settingsJson);
  };

  const handleChannelOtherSettingsChange = (key, value) => {
    // 更新内部状态
    setChannelSettings((prev) => ({ ...prev, [key]: value }));

    // 同步更新到表单字段
    if (formApiRef.current) {
      formApiRef.current.setValue(key, value);
    }

    // 同步更新inputs状态
    setInputs((prev) => ({ ...prev, [key]: value }));

    // 需要更新settings，是一个json，例如{"azure_responses_version": "preview"}
    let settings = {};
    if (inputs.settings) {
      try {
        settings = JSON.parse(inputs.settings);
      } catch (error) {
        console.error('解析设置失败:', error);
      }
    }
    settings[key] = value;
    const settingsJson = JSON.stringify(settings);
    handleInputChange('settings', settingsJson);
  };

  const applyClipboardConfig = (config) => {
    if (!config) return;
    setInputs((prev) => ({
      ...prev,
      key: config.key,
      base_url: config.url,
    }));
    if (formApiRef.current) {
      formApiRef.current.setValue('key', config.key);
      formApiRef.current.setValue('base_url', config.url);
    }
    setClipboardConfig(null);
    showSuccess(t('连接信息已填入'));
  };

  const pasteFromClipboard = async () => {
    if (!navigator?.clipboard?.readText) {
      showError(t('无法读取剪贴板'));
      return;
    }
    try {
      const text = await navigator.clipboard.readText();
      const parsed = parseChannelConnectionString(text);
      if (parsed) {
        applyClipboardConfig(parsed);
      } else {
        showInfo(t('剪贴板中未检测到连接信息'));
      }
    } catch {
      showError(t('无法读取剪贴板'));
    }
  };

  const isIonetLocked = isIonetChannel && isEdit;

  const handleInputChange = (name, value) => {
    if (
      isIonetChannel &&
      isEdit &&
      ['type', 'key', 'base_url'].includes(name)
    ) {
      return;
    }
    if (name === 'models' && Array.isArray(value)) {
      value = Array.from(new Set(value.map((m) => (m || '').trim())));
      if (inputs.type === CLINE_CHANNEL_TYPE) {
        value = collapseClineMappedModels(value, inputs.model_mapping);
      }
    }
    if (formApiRef.current) {
      formApiRef.current.setValue(name, value);
    }

    if (
      name === 'base_url' &&
      value.endsWith('/v1') &&
      inputs.type !== 3 &&
      inputs.type !== TAVILY_CHANNEL_TYPE &&
      inputs.type !== TYPESAFE_CHANNEL_TYPE &&
      inputs.type !== MIMO_CHANNEL_TYPE &&
      inputs.type !== BILIBILI_CHANNEL_TYPE &&
      inputs.type !== BILIBILI_WEB_CHANNEL_TYPE &&
      inputs.type !== CLINE_CHANNEL_TYPE
    ) {
      Modal.confirm({
        title: '警告',
        content:
          '不需要在末尾加/v1，New API会自动处理，添加后可能导致请求失败，是否继续？',
        onOk: () => {
          setInputs((inputs) => ({ ...inputs, [name]: value }));
        },
      });
      return;
    }
    setInputs((inputs) => {
      const next = { ...inputs, [name]: value };
      if (inputs.type === 3 && ['base_url', 'type'].includes(name) && inputs[name] !== value) {
        next.azure_region = '';
        next.azure_region_source = '';
        let settings;
        try { settings = JSON.parse(inputs.settings || '{}'); } catch { settings = {}; }
        next.settings = JSON.stringify({ ...settings, azure_region: '', azure_region_source: '', azure_deployment_models: {} });
      }
      return next;
    });
    if (name === 'type') {
      let localModels = [];
      switch (value) {
        case 3:
          localModels = getChannelModels(value);
          setInputs((prev) => ({ ...prev, models: [], azure_region: '', azure_region_source: '' }));
          break;
        case TAVILY_CHANNEL_TYPE:
        case BILIBILI_CHANNEL_TYPE:
        case BILIBILI_WEB_CHANNEL_TYPE:
          localModels = getChannelModels(value);
          if (!isEdit) {
            const testModel = value === TAVILY_CHANNEL_TYPE
              ? 'tavily-search'
              : value === BILIBILI_WEB_CHANNEL_TYPE
              ? BILIBILI_WEB_TEST_MODEL
              : inputs.test_model || BILIBILI_TEST_MODEL;
            setInputs((prev) => ({
              ...prev,
              base_url: '',
              models: localModels,
              test_model: testModel,
            }));
            formApiRef.current?.setValue('base_url', '');
            formApiRef.current?.setValue('models', localModels);
            formApiRef.current?.setValue('test_model', testModel);
          }
          break;
        case XFYUN_MAAS_CHANNEL_TYPE:
          localModels = getChannelModels(value);
          setInputs((prev) => ({
            ...prev,
            base_url: 'https://maas-api.cn-huabei-1.xf-yun.com',
            models: [],
            upstream_model_update_check_enabled: false,
            upstream_model_update_auto_sync_enabled: false,
          }));
          formApiRef.current?.setValue('base_url', 'https://maas-api.cn-huabei-1.xf-yun.com');
          formApiRef.current?.setValue('models', []);
          formApiRef.current?.setValue('upstream_model_update_check_enabled', false);
          formApiRef.current?.setValue('upstream_model_update_auto_sync_enabled', false);
          break;
        case CLINE_CHANNEL_TYPE:
          localModels = [];
          setInputs((prev) => ({
            ...prev,
            base_url: 'https://api.cline.bot/api',
            models: [],
            cline_auto_sync_free_models_enabled: true,
          }));
          formApiRef.current?.setValue('base_url', 'https://api.cline.bot/api');
          formApiRef.current?.setValue('models', []);
          formApiRef.current?.setValue(
            'cline_auto_sync_free_models_enabled',
            true,
          );
          break;
        case MIMO_CHANNEL_TYPE:
          localModels = getChannelModels(value);
          if (!isEdit) {
            const testModel = inputs.test_model || MIMO_TEST_MODEL;
            setInputs((prev) => ({
              ...prev,
              base_url: 'https://api.xiaomimimo.com',
              models: localModels,
              test_model: testModel,
            }));
            formApiRef.current?.setValue('base_url', 'https://api.xiaomimimo.com');
            formApiRef.current?.setValue('models', localModels);
            formApiRef.current?.setValue('test_model', testModel);
          }
          break;
        case QIANWEN_CHANNEL_TYPE:
          localModels = getChannelModels(value);
          if (!isEdit) {
            const testModel = inputs.test_model || QIANWEN_TEST_MODEL;
            setInputs((prev) => ({
              ...prev,
              base_url: 'https://maas.qianwenaiapi.com',
              models: localModels,
              test_model: testModel,
            }));
            formApiRef.current?.setValue(
              'base_url',
              'https://maas.qianwenaiapi.com',
            );
            formApiRef.current?.setValue('models', localModels);
            formApiRef.current?.setValue('test_model', testModel);
          }
          break;
        case 2:
          localModels = [
            'mj_imagine',
            'mj_variation',
            'mj_reroll',
            'mj_blend',
            'mj_upscale',
            'mj_describe',
            'mj_uploads',
          ];
          break;
        case 5:
          localModels = [
            'swap_face',
            'mj_imagine',
            'mj_video',
            'mj_edits',
            'mj_variation',
            'mj_reroll',
            'mj_blend',
            'mj_upscale',
            'mj_describe',
            'mj_zoom',
            'mj_shorten',
            'mj_modal',
            'mj_inpaint',
            'mj_custom_zoom',
            'mj_high_variation',
            'mj_low_variation',
            'mj_pan',
            'mj_uploads',
          ];
          break;
        case 36:
          localModels = ['suno_music', 'suno_lyrics'];
          break;
        case 45:
          localModels = getChannelModels(value);
          setInputs((prevInputs) => ({
            ...prevInputs,
            base_url: 'https://ark.cn-beijing.volces.com',
          }));
          break;
        case KILO_CHANNEL_TYPE:
          localModels = [];
          setBatch(false);
          setMultiToSingle(false);
          setInputs((prev) => ({
            ...prev,
            base_url: '',
            models: [],
          }));
          formApiRef.current?.setValue('base_url', '');
          formApiRef.current?.setValue('models', []);
          break;
        case MODAL_CHANNEL_TYPE:
          // Modal deployments define their own models; do not retain the
          // OpenAI defaults selected when the creation form first opens.
          localModels = [];
          setInputs((prevInputs) => ({
            ...prevInputs,
            base_url: '',
            models: [],
          }));
          break;
        default:
          localModels = getChannelModels(value);
          break;
      }
      if (
        value !== 3 &&
        value !== MODAL_CHANNEL_TYPE &&
        value !== KILO_CHANNEL_TYPE &&
        value !== CLINE_CHANNEL_TYPE &&
        value !== XFYUN_MAAS_CHANNEL_TYPE &&
        inputs.models.length === 0
      ) {
        setInputs((inputs) => ({ ...inputs, models: localModels }));
      }
      setBasicModels(localModels);

      // 重置手动输入模式状态
      setUseManualInput(false);

      if (value === 57) {
        setBatch(false);
        setMultiToSingle(false);
        setMultiKeyMode('random');
        setVertexKeys([]);
        setVertexFileList([]);
        if (formApiRef.current) {
          formApiRef.current.setValue('vertex_files', []);
        }
        setInputs((prev) => ({ ...prev, vertex_files: [] }));
      }
    }
    //setAutoBan
  };

  const formatJsonField = (fieldName) => {
    const rawValue = (inputs?.[fieldName] ?? '').trim();
    if (!rawValue) return;

    try {
      const parsed = JSON.parse(rawValue);
      handleInputChange(fieldName, JSON.stringify(parsed, null, 2));
    } catch (error) {
      showError(`${t('JSON格式错误')}: ${error.message}`);
    }
  };

  const formatUnixTime = (timestamp) => {
    const value = Number(timestamp || 0);
    if (!value) {
      return t('暂无');
    }
    return new Date(value * 1000).toLocaleString();
  };

  const copyParamOverrideJson = async () => {
    const raw =
      typeof inputs.param_override === 'string'
        ? inputs.param_override.trim()
        : '';
    if (!raw) {
      showInfo(t('暂无可复制 JSON'));
      return;
    }

    let content = raw;
    if (verifyJSON(raw)) {
      try {
        content = JSON.stringify(JSON.parse(raw), null, 2);
      } catch (error) {
        content = raw;
      }
    }

    const ok = await copy(content);
    if (ok) {
      showSuccess(t('参数覆盖 JSON 已复制'));
    } else {
      showError(t('复制失败'));
    }
  };

  const parseParamOverrideInput = () => {
    const raw =
      typeof inputs.param_override === 'string'
        ? inputs.param_override.trim()
        : '';
    if (!raw) return null;
    if (!verifyJSON(raw)) {
      throw new Error(t('当前参数覆盖不是合法的 JSON'));
    }
    return JSON.parse(raw);
  };

  const applyParamOverrideTemplate = (
    templateType = 'operations',
    applyMode = 'fill',
  ) => {
    try {
      const parsedCurrent = parseParamOverrideInput();
      if (templateType === 'legacy') {
        if (applyMode === 'fill') {
          handleInputChange(
            'param_override',
            JSON.stringify(PARAM_OVERRIDE_LEGACY_TEMPLATE, null, 2),
          );
          return;
        }
        const currentLegacy =
          parsedCurrent &&
          typeof parsedCurrent === 'object' &&
          !Array.isArray(parsedCurrent) &&
          !Array.isArray(parsedCurrent.operations)
            ? parsedCurrent
            : {};
        const merged = {
          ...PARAM_OVERRIDE_LEGACY_TEMPLATE,
          ...currentLegacy,
        };
        handleInputChange('param_override', JSON.stringify(merged, null, 2));
        return;
      }

      if (applyMode === 'fill') {
        handleInputChange(
          'param_override',
          JSON.stringify(PARAM_OVERRIDE_OPERATIONS_TEMPLATE, null, 2),
        );
        return;
      }
      const currentOperations =
        parsedCurrent &&
        typeof parsedCurrent === 'object' &&
        !Array.isArray(parsedCurrent) &&
        Array.isArray(parsedCurrent.operations)
          ? parsedCurrent.operations
          : [];
      const merged = {
        operations: [
          ...currentOperations,
          ...PARAM_OVERRIDE_OPERATIONS_TEMPLATE.operations,
        ],
      };
      handleInputChange('param_override', JSON.stringify(merged, null, 2));
    } catch (error) {
      showError(error.message || t('模板应用失败'));
    }
  };

  const clearParamOverride = () => {
    handleInputChange('param_override', '');
  };

  const loadChannel = async () => {
    const requestId = ++channelLoadRequestRef.current;
    setLoading(true);
    let res = await API.get(`/api/channel/${channelId}`);
    if (requestId !== channelLoadRequestRef.current) return;
    if (res === undefined) {
      return;
    }
    const { success, message, data } = res.data;
    if (success) {
      if (data.models === '') {
        data.models = [];
      } else {
        data.models = data.models.split(',');
      }
      if (data.group === '') {
        data.groups = [];
      } else {
        data.groups = data.group.split(',');
      }
      data.retry_times = data.retry_times ?? null;
      data.daily_success_limit = data.daily_success_limit ?? 0;
      if (data.model_mapping !== '') {
        data.model_mapping = JSON.stringify(
          JSON.parse(data.model_mapping),
          null,
          2,
        );
      }
      const chInfo = data.channel_info || {};
      const isMulti = chInfo.is_multi_key === true;
      setIsMultiKeyChannel(isMulti);
      if (isMulti) {
        setBatch(true);
        setMultiToSingle(true);
        const modeVal = chInfo.multi_key_mode || 'random';
        setMultiKeyMode(modeVal);
        data.multi_key_mode = modeVal;
      } else {
        setBatch(false);
        setMultiToSingle(false);
      }
      // 解析渠道额外设置并合并到data中
      data.keyword_redirect_enabled = false;
      data.keyword_redirect_rules = '';
      if (data.setting) {
        try {
          const parsedSettings = JSON.parse(data.setting);
          data.keyword_redirect_enabled =
            parsedSettings.keyword_redirect?.enabled === true;
          data.keyword_redirect_rules = JSON.stringify(
            parsedSettings.keyword_redirect?.rules || {},
            null,
            2,
          );
          data.force_format = parsedSettings.force_format || false;
          data.thinking_to_content =
            parsedSettings.thinking_to_content || false;
          data.model_mapping_full_enabled =
            parsedSettings.model_mapping_full_enabled === true;
          data.show_error_details =
            parsedSettings.show_error_details === true;
          data.stream_only = parsedSettings.stream_only === true;
          data.proxy = parsedSettings.proxy || '';
          data.pass_through_body_enabled =
            parsedSettings.pass_through_body_enabled || false;
          data.system_prompt = parsedSettings.system_prompt || '';
          data.system_prompt_override =
            parsedSettings.system_prompt_override || false;
          const rpmProtection = parsedSettings.rpm_protection;
          data.rpm_protection_enabled = rpmProtection?.enabled === true;
          data.rpm_limit =
            typeof rpmProtection?.rpm_limit === 'number'
              ? rpmProtection.rpm_limit
              : 1000;
          data.rpm_protection_threshold_percent =
            typeof rpmProtection?.protection_threshold_percent === 'number'
              ? rpmProtection.protection_threshold_percent
              : 60;
          data.rpm_ramp_minutes =
            typeof rpmProtection?.ramp_minutes === 'number'
              ? rpmProtection.ramp_minutes
              : 5;
        } catch (error) {
          console.error('解析渠道设置失败:', error);
          data.force_format = false;
          data.thinking_to_content = false;
          data.model_mapping_full_enabled = false;
          data.show_error_details = false;
          data.stream_only = false;
          data.proxy = '';
          data.pass_through_body_enabled = false;
          data.system_prompt = '';
          data.system_prompt_override = false;
          data.rpm_protection_enabled = false;
          data.rpm_limit = 1000;
          data.rpm_protection_threshold_percent = 60;
          data.rpm_ramp_minutes = 5;
        }
      } else {
        data.force_format = false;
        data.thinking_to_content = false;
        data.model_mapping_full_enabled = false;
        data.show_error_details = false;
        data.stream_only = false;
        data.proxy = '';
        data.pass_through_body_enabled = false;
        data.system_prompt = '';
        data.system_prompt_override = false;
        data.rpm_protection_enabled = false;
        data.rpm_limit = 1000;
        data.rpm_protection_threshold_percent = 60;
        data.rpm_ramp_minutes = 5;
      }

      if (data.settings) {
        try {
          const parsedSettings = JSON.parse(data.settings);
          data.azure_responses_version =
            parsedSettings.azure_responses_version || '';
          // 读取 Vertex 密钥格式
          data.vertex_key_type = parsedSettings.vertex_key_type || 'json';
          // 读取 AWS 密钥格式和区域
          data.aws_key_type = parsedSettings.aws_key_type || 'ak_sk';
          // 读取企业账户设置
          data.is_enterprise_account =
            parsedSettings.openrouter_enterprise === true;
          // 读取字段透传控制设置
          data.allow_service_tier = parsedSettings.allow_service_tier || false;
          data.disable_store = parsedSettings.disable_store || false;
          data.allow_safety_identifier =
            parsedSettings.allow_safety_identifier || false;
          data.allow_include_obfuscation =
            parsedSettings.allow_include_obfuscation || false;
          data.remove_gif_images_enabled =
            parsedSettings.remove_gif_images_enabled !== false;
          data.mistral_console_code_interpreter_enabled =
            parsedSettings.mistral_console_code_interpreter_enabled === true;
          data.mistral_console_image_generation_enabled =
            parsedSettings.mistral_console_image_generation_enabled === true;
          data.mistral_console_web_search_enabled =
            parsedSettings.mistral_console_web_search_enabled === true;
          data.opencode_client_headers_enabled =
            parsedSettings.opencode_client_headers_enabled !== false;
          data.opencode_auto_sync_free_models_enabled =
            parsedSettings.opencode_auto_sync_free_models_enabled === true;
          data.conversation_log_enabled =
            parsedSettings.conversation_log_enabled === true;
          data.allow_inference_geo =
            parsedSettings.allow_inference_geo || false;
          data.allow_speed = parsedSettings.allow_speed || false;
          data.claude_beta_query = parsedSettings.claude_beta_query || false;
          data.xai_codex_compatibility_enabled =
            parsedSettings.xai_codex_compatibility_enabled === true;
          data.custom_model_list_url =
            parsedSettings.custom_model_list_url || '';
          data.modal_keepalive_enabled =
            parsedSettings.modal_keepalive_enabled === true;
          data.modal_keepalive_interval_seconds =
            Number(parsedSettings.modal_keepalive_interval_seconds) > 0
              ? Math.trunc(
                  Number(parsedSettings.modal_keepalive_interval_seconds),
                )
              : 30;
          data.openrouter_auto_sync_free_and_alpha_models_enabled =
            parsedSettings.openrouter_auto_sync_free_and_alpha_models_enabled ===
            true;
          data.kilo_anonymous_enabled =
            parsedSettings.kilo_anonymous_enabled === true;
          data.kilo_auto_sync_free_models_enabled =
            parsedSettings.kilo_auto_sync_free_models_enabled === true;
          data.kilo_free_model_name_simplification_enabled =
            parsedSettings.kilo_free_model_name_simplification_enabled === true;
          data.cline_auto_sync_free_models_enabled =
            parsedSettings.cline_auto_sync_free_models_enabled !== false;
          data.openrouter_free_model_name_simplification_enabled =
            parsedSettings.openrouter_free_model_name_simplification_enabled ===
            true;
          data.upstream_model_update_check_enabled =
            parsedSettings.upstream_model_update_check_enabled === true;
          data.upstream_model_update_auto_sync_enabled =
            parsedSettings.upstream_model_update_auto_sync_enabled === true;
          data.upstream_model_update_last_check_time =
            Number(parsedSettings.upstream_model_update_last_check_time) || 0;
          data.upstream_model_update_last_detected_models = Array.isArray(
            parsedSettings.upstream_model_update_last_detected_models,
          )
            ? parsedSettings.upstream_model_update_last_detected_models
            : [];
          data.upstream_model_update_ignored_models = Array.isArray(
            parsedSettings.upstream_model_update_ignored_models,
          )
            ? parsedSettings.upstream_model_update_ignored_models.join(',')
            : '';
        } catch (error) {
          console.error('解析其他设置失败:', error);
          data.azure_responses_version = '';
          data.region = '';
          data.vertex_key_type = 'json';
          data.aws_key_type = 'ak_sk';
          data.is_enterprise_account = false;
          data.allow_service_tier = false;
          data.disable_store = false;
          data.allow_safety_identifier = false;
          data.allow_include_obfuscation = false;
          data.remove_gif_images_enabled = true;
          data.mistral_console_code_interpreter_enabled = false;
          data.mistral_console_image_generation_enabled = false;
          data.mistral_console_web_search_enabled = false;
          data.opencode_client_headers_enabled = true;
          data.opencode_auto_sync_free_models_enabled = false;
          data.conversation_log_enabled = false;
          data.allow_inference_geo = false;
          data.allow_speed = false;
          data.claude_beta_query = false;
          data.xai_codex_compatibility_enabled = false;
          data.custom_model_list_url = '';
          data.modal_keepalive_enabled = false;
          data.modal_keepalive_interval_seconds = 30;
          data.openrouter_auto_sync_free_and_alpha_models_enabled = false;
          data.openrouter_free_model_name_simplification_enabled = false;
          data.kilo_anonymous_enabled = false;
          data.kilo_auto_sync_free_models_enabled = false;
          data.kilo_free_model_name_simplification_enabled = false;
          data.cline_auto_sync_free_models_enabled = true;
          data.upstream_model_update_check_enabled = false;
          data.upstream_model_update_auto_sync_enabled = false;
          data.upstream_model_update_last_check_time = 0;
          data.upstream_model_update_last_detected_models = [];
          data.upstream_model_update_ignored_models = '';
        }
      } else {
        // 兼容历史数据：老渠道没有 settings 时，默认按 json 展示
        data.vertex_key_type = 'json';
        data.aws_key_type = 'ak_sk';
        data.is_enterprise_account = false;
        data.allow_service_tier = false;
        data.disable_store = false;
        data.allow_safety_identifier = false;
        data.allow_include_obfuscation = false;
        data.remove_gif_images_enabled = true;
        data.mistral_console_code_interpreter_enabled = false;
        data.mistral_console_image_generation_enabled = false;
        data.mistral_console_web_search_enabled = false;
        data.opencode_client_headers_enabled = true;
        data.opencode_auto_sync_free_models_enabled = false;
        data.conversation_log_enabled = false;
        data.allow_inference_geo = false;
        data.allow_speed = false;
        data.claude_beta_query = false;
        data.xai_codex_compatibility_enabled = false;
        data.custom_model_list_url = '';
        data.modal_keepalive_enabled = false;
        data.modal_keepalive_interval_seconds = 30;
        data.openrouter_auto_sync_free_and_alpha_models_enabled = false;
        data.openrouter_free_model_name_simplification_enabled = false;
        data.kilo_anonymous_enabled = false;
        data.kilo_auto_sync_free_models_enabled = false;
        data.kilo_free_model_name_simplification_enabled = false;
        data.cline_auto_sync_free_models_enabled = true;
        data.upstream_model_update_check_enabled = false;
        data.upstream_model_update_auto_sync_enabled = false;
        data.upstream_model_update_last_check_time = 0;
        data.upstream_model_update_last_detected_models = [];
        data.upstream_model_update_ignored_models = '';
      }

      if (
        data.type === 45 &&
        (!data.base_url ||
          (typeof data.base_url === 'string' && data.base_url.trim() === ''))
      ) {
        data.base_url = 'https://ark.cn-beijing.volces.com';
      }

      const bilibiliSettings = (() => {
        try { return JSON.parse(data.settings || '{}'); } catch { return {}; }
      })();
      data.bilibili_web_source_language = bilibiliSettings.bilibili_web_source_language || 'zh';
      data.bilibili_web_target_language = bilibiliSettings.bilibili_web_target_language || 'en';
      data.azure_resource_id = bilibiliSettings.azure_resource_id || '';
      data.azure_region = bilibiliSettings.azure_region || '';
      data.azure_region_source = bilibiliSettings.azure_region_source || '';
      data.azure_auto_model_mapping =
        bilibiliSettings.azure_auto_model_mapping !== false;
      setSavedAzureDraft({ channelId, json: JSON.stringify(azureConnectionDraft(data)) });
      initialBaseUrlRef.current = data.base_url || '';
      data.clear_key = false;
      setInputs(data);
      if (formApiRef.current) {
        formApiRef.current.setValues(data);
      }
      if (data.auto_ban === 0) {
        setAutoBan(false);
      } else {
        setAutoBan(true);
      }
      // 同步企业账户状态
      setIsEnterpriseAccount(data.is_enterprise_account || false);
      setBasicModels(getChannelModels(data.type));
      // 同步更新channelSettings状态显示
      setChannelSettings({
        force_format: data.force_format,
        thinking_to_content: data.thinking_to_content,
        model_mapping_full_enabled: data.model_mapping_full_enabled,
        show_error_details: data.show_error_details,
        stream_only: data.stream_only,
        proxy: data.proxy,
        pass_through_body_enabled: data.pass_through_body_enabled,
        system_prompt: data.system_prompt,
        system_prompt_override: data.system_prompt_override || false,
      });
      initialModelsRef.current = (data.models || [])
        .map((model) => (model || '').trim())
        .filter(Boolean);
      initialModelMappingRef.current = data.model_mapping || '';
      initialStatusCodeMappingRef.current = data.status_code_mapping || '';

      let parsedIonet = null;
      if (data.other_info) {
        try {
          const maybeMeta = JSON.parse(data.other_info);
          if (
            maybeMeta &&
            typeof maybeMeta === 'object' &&
            maybeMeta.source === 'ionet'
          ) {
            parsedIonet = maybeMeta;
          }
        } catch (error) {
          // ignore parse error
        }
      }
      const managedByIonet = !!parsedIonet;
      setIsIonetChannel(managedByIonet);
      setIonetMetadata(parsedIonet);
    } else {
      showError(message);
    }
    setLoading(false);
  };

  const fetchUpstreamModelList = async (name, options = {}) => {
    const silent = !!options.silent;
    if (inputs.type === 3) {
      const result = await azureDiscovery.discover('models');
      if (!result || result.model_error) return null;
      if (!silent) setModelModalVisible(true);
      return options.rawDeploymentIDs
        ? result.models
        : getAzureDiscoveryModelConfig(inputs, result).models;
    }
    setLoading(true);
    const models = [];
    let err = false;
    let errorMessage = '';

    if (isEdit && !(isKeyOptionalChannel(inputs.type) && inputs.clear_key)) {
      // 如果是编辑模式，使用已有的 channelId 获取模型列表
      try {
        const res = await API.get('/api/channel/fetch_models/' + channelId, {
          params:
            inputs.type === 63
              ? {
                  opencode_free_only:
                    !!inputs.opencode_auto_sync_free_models_enabled,
                }
              : inputs.type === CLINE_CHANNEL_TYPE
              ? {
                  cline_free_only:
                    inputs.cline_auto_sync_free_models_enabled !== false,
                }
              : inputs.type === KILO_CHANNEL_TYPE
              ? {
                  kilo_free_only: !!inputs.kilo_auto_sync_free_models_enabled,
                }
              : undefined,
          skipErrorHandler: true,
        });
        if (res && res.data && res.data.success) {
          models.push(...res.data.data);
        } else {
          err = true;
          errorMessage = res?.data?.message || '';
        }
      } catch (error) {
        err = true;
        errorMessage = error?.response?.data?.message || error?.message || '';
      }
    } else {
      // 如果是新建模式，通过后端代理获取模型列表
      let fetchKey =
        isKeyOptionalChannel(inputs.type) && inputs.clear_key
          ? ''
          : inputs?.['key'] || '';
      if (
        isVertexChannel(inputs.type) &&
        getServiceAccountKeyType(inputs.type, inputs.vertex_key_type) === 'json'
      ) {
        if (useManualInput) {
          try {
            fetchKey = JSON.stringify(JSON.parse(fetchKey));
          } catch {
            fetchKey = '';
            errorMessage = t('密钥格式无效，请输入有效的 JSON 格式密钥');
          }
        } else {
          let parsedKey = vertexKeys[0];
          if (!parsedKey && vertexFileList[0]?.fileInstance) {
            try {
              parsedKey = JSON.parse(await vertexFileList[0].fileInstance.text());
            } catch (error) {
              errorMessage = t('解析密钥文件失败: {{msg}}', {
                msg: error?.message || t('未知错误'),
              });
            }
          }
          fetchKey = parsedKey ? JSON.stringify(parsedKey) : '';
        }
      }

      if (!fetchKey && !isKiloAnonymous && !isKeyOptionalChannel(inputs.type)) {
        errorMessage = errorMessage || t('请填写密钥');
        err = true;
      } else {
        try {
          const res = await API.post(
            '/api/channel/fetch_models',
            {
              base_url: inputs['base_url'],
              type: inputs['type'],
              key: fetchKey,
              header_override: inputs['header_override'],
              custom_model_list_url: inputs['custom_model_list_url'],
              vertex_key_type: inputs['vertex_key_type'],
              aws_key_type: inputs['aws_key_type'],
              other: inputs['other'],
              proxy: inputs['proxy'],
              kilo_free_only:
                inputs.type === KILO_CHANNEL_TYPE &&
                !!inputs.kilo_auto_sync_free_models_enabled,
              kilo_anonymous_enabled: isKiloAnonymous,
              opencode_free_only:
                inputs.type === 63 && !!inputs.opencode_auto_sync_free_models_enabled,
              cline_free_only:
                inputs.type === CLINE_CHANNEL_TYPE
                  ? inputs.cline_auto_sync_free_models_enabled !== false
                  : undefined,
            },
            { skipErrorHandler: true },
          );

          if (res && res.data && res.data.success) {
            models.push(...res.data.data);
          } else {
            err = true;
            errorMessage = res?.data?.message || '';
          }
        } catch (error) {
          err = true;
          errorMessage = error?.response?.data?.message || error?.message || '';
        }
      }
    }

    if (!err) {
      const uniqueModels = Array.from(new Set(models));
      setFetchedModels(uniqueModels);
      if (!silent) {
        setModelModalVisible(true);
      }
      setLoading(false);
      return uniqueModels;
    } else {
      showError(
        errorMessage
          ? `${t('获取模型列表失败')}: ${errorMessage}`
          : t('获取模型列表失败'),
      );
    }
    setLoading(false);
    return null;
  };

  const openModelMappingValueModal = async ({ pairKey, value }) => {
    const mappingKey = String(pairKey ?? '').trim();
    if (!mappingKey) return;

    if (!isManualModelFetchSupported(inputs.type, inputs.vertex_key_type, inputs.custom_model_list_url)) {
      return;
    }

    let modelsToUse =
      inputs.type === 3
        ? azureDiscovery.result?.model_error
          ? []
          : azureDiscovery.result?.models || []
        : fetchedModels;
    if (!Array.isArray(modelsToUse) || modelsToUse.length === 0) {
      const fetched = await fetchUpstreamModelList('models', {
        silent: true,
        rawDeploymentIDs: inputs.type === 3,
      });
      if (Array.isArray(fetched)) {
        modelsToUse = fetched;
      }
    }

    if (!Array.isArray(modelsToUse) || modelsToUse.length === 0) {
      showInfo(t('暂无模型'));
      return;
    }

    const normalizedModelsToUse = Array.from(
      new Set(
        modelsToUse.map((model) => String(model ?? '').trim()).filter(Boolean),
      ),
    );
    const currentValue = String(value ?? '').trim();

    setModelMappingValueModalModels(normalizedModelsToUse);
    setModelMappingValueKey(mappingKey);
    setModelMappingValueSelected(
      normalizedModelsToUse.includes(currentValue) ? currentValue : '',
    );
    setModelMappingValueModalVisible(true);
  };

  const fetchModels = async () => {
    try {
      let res = await API.get(`/api/channel/models`);
      const localModelOptions = res.data.data.map((model) => {
        const id = (model.id || '').trim();
        return {
          key: id,
          label: id,
          value: id,
        };
      });
      setOriginModelOptions(localModelOptions);
      setFullModels(res.data.data.map((model) => model.id));
      setBasicModels(
        res.data.data
          .filter((model) => {
            return model.id.startsWith('gpt-') || model.id.startsWith('text-');
          })
          .map((model) => model.id),
      );
    } catch (error) {
      showError(error.message);
    }
  };

  const fetchGroups = async () => {
    try {
      let res = await API.get(`/api/group/`);
      if (res === undefined) {
        return;
      }
      setGroupOptions(
        res.data.data
          .map((group) => ({
            label: group,
            value: group,
          }))
          .sort((a, b) => a.value.localeCompare(b.value)),
      );
    } catch (error) {
      showError(error.message);
    }
  };

  const fetchModelGroups = async () => {
    try {
      const res = await API.get('/api/prefill_group?type=model');
      if (res?.data?.success) {
        setModelGroups(res.data.data || []);
      }
    } catch (error) {
      // ignore
    }
  };

  // 查看渠道密钥（透明验证）
  const handleShow2FAModal = async () => {
    try {
      // 使用 withVerification 包装，会自动处理需要验证的情况
      const result = await withVerification(
        createApiCalls.viewChannelKey(channelId),
        {
          title: t('查看渠道密钥'),
          description: t('为了保护账户安全，请验证您的身份。'),
          preferredMethod: 'passkey', // 优先使用 Passkey
        },
      );

      // 如果直接返回了结果（已验证），显示密钥
      if (result && result.success && result.data?.key) {
        showSuccess(t('密钥获取成功'));
        setKeyDisplayState({
          showModal: true,
          keyData: result.data.key,
        });
      }
    } catch (error) {
      console.error('Failed to view channel key:', error);
      showError(error.message || t('获取密钥失败'));
    }
  };

  const handleCodexOAuthGenerated = (key) => {
    handleInputChange('key', key);
    formatJsonField('key');
  };

  const handleRefreshCodexCredential = async () => {
    if (!isEdit) return;

    setCodexCredentialRefreshing(true);
    try {
      const res = await API.post(
        `/api/channel/${channelId}/codex/refresh`,
        {},
        { skipErrorHandler: true },
      );
      if (!res?.data?.success) {
        throw new Error(res?.data?.message || 'Failed to refresh credential');
      }
      showSuccess(t('凭证已刷新'));
    } catch (error) {
      showError(error.message || t('刷新失败'));
    } finally {
      setCodexCredentialRefreshing(false);
    }
  };

  useEffect(() => {
    if (inputs.type !== 45) {
      doubaoApiClickCountRef.current = 0;
      setDoubaoApiEditUnlocked(false);
    }
  }, [inputs.type]);

  useEffect(() => {
    const modelMap = new Map();

    const availableOptions =
      inputs.type === 3 && azureDiscovery.result?.model_source
        ? getAzureDiscoveryModelConfig(inputs, azureDiscovery.result).models.map(
            (value) => ({ key: value, label: value, value }),
          )
        : originModelOptions;
    availableOptions.forEach((option) => {
      const v = (option.value || '').trim();
      if (!modelMap.has(v)) {
        modelMap.set(v, option);
      }
    });

    inputs.models.forEach((model) => {
      const v = (model || '').trim();
      if (!modelMap.has(v)) {
        modelMap.set(v, {
          key: v,
          label: v,
          value: v,
        });
      }
    });

    const categories = getModelCategories(t);
    const optionsWithIcon = Array.from(modelMap.values()).map((opt) => {
      const modelName = opt.value;
      let icon = null;
      for (const [key, category] of Object.entries(categories)) {
        if (key !== 'all' && category.filter({ model_name: modelName })) {
          icon = category.icon;
          break;
        }
      }
      return {
        ...opt,
        label: (
          <span className='flex items-center gap-1'>
            {icon}
            {modelName}
          </span>
        ),
      };
    });

    setModelOptions(optionsWithIcon);
  }, [
    originModelOptions,
    inputs.models,
    inputs.type,
    inputs.azure_auto_model_mapping,
    inputs.model_mapping,
    azureDiscovery.result,
    t,
  ]);

  useEffect(() => {
    fetchModels().then();
    fetchGroups().then();
    if (!isEdit) {
      initialBaseUrlRef.current = '';
      setInputs(originInputs);
      if (formApiRef.current) {
        formApiRef.current.setValues(originInputs);
      }
      let localModels = getChannelModels(inputs.type);
      setBasicModels(localModels);
      setInputs((inputs) => ({ ...inputs, models: localModels }));
    }
  }, [props.editingChannel.id]);

  useEffect(() => {
    if (formApiRef.current) {
      formApiRef.current.setValues(inputs);
    }
  }, [inputs]);

  useEffect(() => {
    setModelSearchValue('');
    channelLoadRequestRef.current += 1;
    if (props.visible) {
      if (isEdit) {
        loadChannel();
      } else {
        formApiRef.current?.setValues(getInitValues());
        try {
          navigator?.clipboard?.readText()?.then((text) => {
            const parsed = parseChannelConnectionString(text);
            if (parsed) {
              setClipboardConfig(parsed);
            }
          }).catch(() => {});
        } catch {}
      }
      fetchModelGroups();
      // 重置手动输入模式状态
      setUseManualInput(false);
    } else {
      // 统一的模态框关闭重置逻辑
      resetModalState();
    }
  }, [props.visible, channelId]);

  useEffect(() => {
    if (!isEdit) {
      initialModelsRef.current = [];
      initialModelMappingRef.current = '';
      initialStatusCodeMappingRef.current = '';
    }
  }, [isEdit, props.visible]);

  useEffect(() => {
    return () => {
      if (statusCodeRiskConfirmResolverRef.current) {
        statusCodeRiskConfirmResolverRef.current(false);
        statusCodeRiskConfirmResolverRef.current = null;
      }
    };
  }, []);

  // 统一的模态框重置函数
  const resetModalState = () => {
    setSavedAzureDraft(null);
    resolveStatusCodeRiskConfirm(false);
    formApiRef.current?.reset();
    // 重置渠道设置状态
    setChannelSettings({
      force_format: false,
      thinking_to_content: false,
      model_mapping_full_enabled: false,
      show_error_details: false,
      stream_only: false,
      proxy: '',
      pass_through_body_enabled: false,
      system_prompt: '',
      system_prompt_override: false,
    });
    // 重置密钥模式状态
    setIsMultiKeyChannel(false);
    setBatch(false);
    setMultiToSingle(false);
    setMultiKeyMode('random');
    setKeyMode('append');
    // 重置企业账户状态
    setIsEnterpriseAccount(false);
    // 重置豆包隐藏入口状态
    setDoubaoApiEditUnlocked(false);
    doubaoApiClickCountRef.current = 0;
    setModelSearchValue('');
    // 清空表单中的key_mode字段
    if (formApiRef.current) {
      formApiRef.current.setValue('key_mode', undefined);
    }
    // 重置本地输入，避免下次打开残留上一次的 JSON 字段值
    setInputs(getInitValues());
    // 重置密钥显示状态
    resetKeyDisplayState();
    // 重置剪贴板检测状态
    setClipboardConfig(null);
  };

  const handleVertexUploadChange = ({ fileList }) => {
    vertexErroredNames.current.clear();
    (async () => {
      let validFiles = [];
      let keys = [];
      const errorNames = [];
      for (const item of fileList) {
        const fileObj = item.fileInstance;
        if (!fileObj) continue;
        try {
          const txt = await fileObj.text();
          keys.push(JSON.parse(txt));
          validFiles.push(item);
        } catch (err) {
          if (!vertexErroredNames.current.has(item.name)) {
            errorNames.push(item.name);
            vertexErroredNames.current.add(item.name);
          }
        }
      }

      // 非批量模式下只保留一个文件（最新选择的），避免重复叠加
      if (!batch && validFiles.length > 1) {
        validFiles = [validFiles[validFiles.length - 1]];
        keys = [keys[keys.length - 1]];
      }

      setVertexKeys(keys);
      setVertexFileList(validFiles);
      if (formApiRef.current) {
        formApiRef.current.setValue('vertex_files', validFiles);
      }
      setInputs((prev) => ({ ...prev, vertex_files: validFiles }));

      if (errorNames.length > 0) {
        showError(
          t('以下文件解析失败，已忽略：{{list}}', {
            list: errorNames.join(', '),
          }),
        );
      }
    })();
  };

  const confirmMissingModelMappings = (missingModels) =>
    new Promise((resolve) => {
      const modal = Modal.confirm({
        title: t('模型未加入列表，可能无法调用'),
        content: (
          <div className='text-sm leading-6'>
            <div>
              {t(
                '模型重定向里的下列模型尚未添加到“模型”列表，调用时会因为缺少可用模型而失败：',
              )}
            </div>
            <div className='font-mono text-xs break-all text-red-600 mt-1'>
              {missingModels.join(', ')}
            </div>
            <div className='mt-2'>
              {t(
                '你可以在“自定义模型名称”处手动添加它们，然后点击填入后再提交，或者直接使用下方操作自动处理。',
              )}
            </div>
          </div>
        ),
        centered: true,
        footer: (
          <Space align='center' className='w-full justify-end'>
            <Button
              type='tertiary'
              onClick={() => {
                modal.destroy();
                resolve('cancel');
              }}
            >
              {t('返回修改')}
            </Button>
            <Button
              type='primary'
              theme='light'
              onClick={() => {
                modal.destroy();
                resolve('submit');
              }}
            >
              {t('直接提交')}
            </Button>
            <Button
              type='primary'
              theme='solid'
              onClick={() => {
                modal.destroy();
                resolve('add');
              }}
            >
              {t('添加后提交')}
            </Button>
          </Space>
        ),
      });
    });

  const resolveStatusCodeRiskConfirm = (confirmed) => {
    setStatusCodeRiskConfirmVisible(false);
    setStatusCodeRiskDetailItems([]);
    if (statusCodeRiskConfirmResolverRef.current) {
      statusCodeRiskConfirmResolverRef.current(confirmed);
      statusCodeRiskConfirmResolverRef.current = null;
    }
  };

  const confirmStatusCodeRisk = (detailItems) =>
    new Promise((resolve) => {
      statusCodeRiskConfirmResolverRef.current = resolve;
      setStatusCodeRiskDetailItems(detailItems);
      setStatusCodeRiskConfirmVisible(true);
    });

  const hasModelConfigChanged = (normalizedModels, modelMappingStr) => {
    if (!isEdit) return true;
    const initialModels = initialModelsRef.current;
    if (normalizedModels.length !== initialModels.length) {
      return true;
    }
    for (let i = 0; i < normalizedModels.length; i++) {
      if (normalizedModels[i] !== initialModels[i]) {
        return true;
      }
    }
    const normalizedMapping = (modelMappingStr || '').trim();
    const initialMapping = (initialModelMappingRef.current || '').trim();
    return normalizedMapping !== initialMapping;
  };

  const submit = async () => {
    const formValues = formApiRef.current ? formApiRef.current.getValues() : {};
    let localInputs = { ...formValues };
    let keywordRedirectRules;
    try {
      keywordRedirectRules = parseStringMap(inputs.keyword_redirect_rules || '');
    } catch {
      showError(t('请修正关键词重定向规则后再保存'));
      return;
    }
    if (isKeyOptionalChannel(localInputs.type)) {
      localInputs.key = (localInputs.key || '').trim();
      if (!isEdit && batch && !(localInputs.key || '').trim()) {
        showInfo(t('无上游密钥时仅支持单渠道创建'));
        return;
      }
      if (isEdit && localInputs.clear_key) delete localInputs.key;
    } else {
      delete localInputs.clear_key;
    }
    localInputs.param_override = inputs.param_override;
    const kiloAnonymous =
      localInputs.type === KILO_CHANNEL_TYPE &&
      localInputs.kilo_anonymous_enabled === true;
    if (kiloAnonymous && batch) {
      showInfo(t('Kilo 匿名模式仅支持单渠道'));
      return;
    }

    if (localInputs.type === 57) {
      if (batch) {
        showInfo(t('Codex 渠道不支持批量创建'));
        return;
      }

      const rawKey = (localInputs.key || '').trim();
      if (!isEdit && rawKey === '') {
        showInfo(t('请输入密钥！'));
        return;
      }

      if (rawKey !== '') {
        if (!verifyJSON(rawKey)) {
          showInfo(t('密钥必须是合法的 JSON 格式！'));
          return;
        }
        try {
          const parsed = JSON.parse(rawKey);
          if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
            showInfo(t('密钥必须是 JSON 对象'));
            return;
          }
          const accessToken = String(parsed.access_token || '').trim();
          const accountId = String(parsed.account_id || '').trim();
          if (!accessToken) {
            showInfo(t('密钥 JSON 必须包含 access_token'));
            return;
          }
          if (!accountId) {
            showInfo(t('密钥 JSON 必须包含 account_id'));
            return;
          }
          localInputs.key = JSON.stringify(parsed);
        } catch (error) {
          showInfo(t('密钥必须是合法的 JSON 格式！'));
          return;
        }
      }
    }

    if (isServiceAccountChannel(localInputs.type)) {
      const keyType = getServiceAccountKeyType(
        localInputs.type,
        localInputs.vertex_key_type,
      );
      if (keyType === 'api_key') {
        // 直接作为普通字符串密钥处理
        if (!isEdit && (!localInputs.key || localInputs.key.trim() === '')) {
          showInfo(t('请输入密钥！'));
          return;
        }
      } else {
        // JSON 服务账号密钥
        if (useManualInput) {
          if (localInputs.key && localInputs.key.trim() !== '') {
            try {
              const parsedKey = JSON.parse(localInputs.key);
              localInputs.key = JSON.stringify(parsedKey);
            } catch (err) {
              showError(t('密钥格式无效，请输入有效的 JSON 格式密钥'));
              return;
            }
          } else if (!isEdit) {
            showInfo(t('请输入密钥！'));
            return;
          }
        } else {
          // 文件上传模式
          let keys = vertexKeys;
          if (keys.length === 0 && vertexFileList.length > 0) {
            try {
              const parsed = await Promise.all(
                vertexFileList.map(async (item) => {
                  const fileObj = item.fileInstance;
                  if (!fileObj) return null;
                  const txt = await fileObj.text();
                  return JSON.parse(txt);
                }),
              );
              keys = parsed.filter(Boolean);
            } catch (err) {
              showError(t('解析密钥文件失败: {{msg}}', { msg: err.message }));
              return;
            }
          }
          if (keys.length === 0) {
            if (!isEdit) {
              showInfo(t('请上传密钥文件！'));
              return;
            } else {
              delete localInputs.key;
            }
          } else {
            localInputs.key = batch
              ? JSON.stringify(keys)
              : JSON.stringify(keys[0]);
          }
        }
      }
    }

    // 如果是编辑模式且 key 为空字符串，避免提交空值覆盖旧密钥
    if (isEdit && (!localInputs.key || localInputs.key.trim() === '')) {
      delete localInputs.key;
    }
    delete localInputs.vertex_files;

    if (
      !isEdit &&
      (!localInputs.name ||
        (!localInputs.key && !isKeyOptionalChannel(localInputs.type)))
    ) {
      showInfo(t('请填写渠道名称和渠道密钥！'));
      return;
    }
    if (!Array.isArray(localInputs.models) || localInputs.models.length === 0) {
      showInfo(t('请至少选择一个模型！'));
      return;
    }
    if (
      (localInputs.type === 45 ||
        localInputs.type === MODAL_CHANNEL_TYPE ||
        isSelfHostedChannel(localInputs.type)) &&
      (!localInputs.base_url || localInputs.base_url.trim() === '')
    ) {
      showInfo(t('请输入API地址！'));
      return;
    }
    const hasModelMapping =
      typeof localInputs.model_mapping === 'string' &&
      localInputs.model_mapping.trim() !== '';
    let parsedModelMapping = null;
    if (hasModelMapping) {
      if (!verifyJSON(localInputs.model_mapping)) {
        showInfo(t('模型映射必须是合法的 JSON 格式！'));
        return;
      }
      try {
        parsedModelMapping = JSON.parse(localInputs.model_mapping);
      } catch (error) {
        showInfo(t('模型映射必须是合法的 JSON 格式！'));
        return;
      }
    }

    const normalizedModels = (localInputs.models || [])
      .map((model) => (model || '').trim())
      .filter(Boolean);
    localInputs.models = normalizedModels;

    if (
      parsedModelMapping &&
      typeof parsedModelMapping === 'object' &&
      !Array.isArray(parsedModelMapping)
    ) {
      const modelSet = new Set(normalizedModels);
      const missingModels = Object.keys(parsedModelMapping)
        .map((key) => (key || '').trim())
        .filter((key) => key && !modelSet.has(key));
      const shouldPromptMissing =
        missingModels.length > 0 &&
        hasModelConfigChanged(normalizedModels, localInputs.model_mapping);
      if (shouldPromptMissing) {
        const confirmAction = await confirmMissingModelMappings(missingModels);
        if (confirmAction === 'cancel') {
          return;
        }
        if (confirmAction === 'add') {
          const updatedModels = Array.from(
            new Set([...normalizedModels, ...missingModels]),
          );
          localInputs.models = updatedModels;
          handleInputChange('models', updatedModels);
        }
      }
    }

    const invalidStatusCodeEntries = collectInvalidStatusCodeEntries(
      localInputs.status_code_mapping,
    );
    if (invalidStatusCodeEntries.length > 0) {
      showError(
        `${t('状态码复写包含无效的状态码')}: ${invalidStatusCodeEntries.join(', ')}`,
      );
      return;
    }

    const riskyStatusCodeRedirects = collectNewDisallowedStatusCodeRedirects(
      initialStatusCodeMappingRef.current,
      localInputs.status_code_mapping,
    );
    if (riskyStatusCodeRedirects.length > 0) {
      const confirmed = await confirmStatusCodeRisk(riskyStatusCodeRedirects);
      if (!confirmed) {
        return;
      }
    }

    if (localInputs.base_url && localInputs.base_url.endsWith('/')) {
      localInputs.base_url = localInputs.base_url.slice(
        0,
        localInputs.base_url.length - 1,
      );
    }
    if (localInputs.type === 18 && localInputs.other === '') {
      localInputs.other = 'v2.1';
    }

    const parsedRPMLimit = Number(localInputs.rpm_limit);
    const parsedRPMThreshold = Number(
      localInputs.rpm_protection_threshold_percent,
    );
    const parsedRPMRampMinutes = Number(localInputs.rpm_ramp_minutes);

    // 生成渠道额外设置JSON
    const channelExtraSettings = {
      keyword_redirect: {
        enabled: localInputs.keyword_redirect_enabled === true,
        rules: keywordRedirectRules,
      },
      force_format: localInputs.force_format || false,
      thinking_to_content: localInputs.thinking_to_content || false,
      model_mapping_full_enabled:
        localInputs.model_mapping_full_enabled === true,
      show_error_details: localInputs.show_error_details === true,
      stream_only: localInputs.stream_only === true,
      proxy: localInputs.proxy || '',
      pass_through_body_enabled: localInputs.pass_through_body_enabled || false,
      system_prompt: localInputs.system_prompt || '',
      system_prompt_override: localInputs.system_prompt_override || false,
      rpm_protection: {
        enabled: localInputs.rpm_protection_enabled === true,
        rpm_limit: Number.isFinite(parsedRPMLimit)
          ? Math.max(0, Math.trunc(parsedRPMLimit))
          : 1000,
        protection_threshold_percent: Number.isFinite(parsedRPMThreshold)
          ? Math.trunc(parsedRPMThreshold)
          : 60,
        ramp_minutes: Number.isFinite(parsedRPMRampMinutes)
          ? Math.trunc(parsedRPMRampMinutes)
          : 5,
      },
    };
    localInputs.setting = JSON.stringify(channelExtraSettings);

    // 处理 settings 字段（包括企业账户设置和字段透传控制）
    let settings = {};
    if (localInputs.settings) {
      try {
        settings = JSON.parse(localInputs.settings);
      } catch (error) {
        console.error('解析settings失败:', error);
      }
    }

    // type === 20: 设置企业账户标识，无论是true还是false都要传到后端
    if (localInputs.type === 63) {
      settings.opencode_auto_sync_free_models_enabled =
        localInputs.opencode_auto_sync_free_models_enabled === true;
    } else {
      delete settings.opencode_auto_sync_free_models_enabled;
    }
    if (localInputs.type === CLINE_CHANNEL_TYPE) {
      settings.cline_auto_sync_free_models_enabled =
        localInputs.cline_auto_sync_free_models_enabled !== false;
    } else {
      delete settings.cline_auto_sync_free_models_enabled;
      delete settings.cline_free_model_managed_models;
      delete settings.cline_model_generated_mappings;
      delete settings.cline_free_model_pending_mappings;
    }
    if (localInputs.type === KILO_CHANNEL_TYPE) {
      settings.kilo_anonymous_enabled = kiloAnonymous;
      settings.kilo_auto_sync_free_models_enabled =
        localInputs.kilo_auto_sync_free_models_enabled === true;
      settings.kilo_free_model_name_simplification_enabled =
        settings.kilo_auto_sync_free_models_enabled &&
        localInputs.kilo_free_model_name_simplification_enabled === true;
    } else {
      Object.keys(settings)
        .filter((key) => key.startsWith('kilo_'))
        .forEach((key) => delete settings[key]);
    }
    if (localInputs.type === 20) {
      settings.openrouter_enterprise =
        localInputs.is_enterprise_account === true;
      settings.openrouter_auto_sync_free_and_alpha_models_enabled =
        localInputs.openrouter_auto_sync_free_and_alpha_models_enabled === true;
      settings.openrouter_free_model_name_simplification_enabled =
        settings.openrouter_auto_sync_free_and_alpha_models_enabled &&
        localInputs.openrouter_free_model_name_simplification_enabled === true;
    } else if (
      'openrouter_auto_sync_free_and_alpha_models_enabled' in settings ||
      'openrouter_free_model_name_simplification_enabled' in settings
    ) {
      delete settings.openrouter_auto_sync_free_and_alpha_models_enabled;
      delete settings.openrouter_free_model_name_simplification_enabled;
    }

    // type === 33 (AWS): 保存 aws_key_type 到 settings
    if (localInputs.type === 33) {
      settings.aws_key_type = localInputs.aws_key_type || 'ak_sk';
    }

    // Vertex/GCP: 始终保存服务账号密钥格式到 settings，避免编辑时被重置
    if (isServiceAccountChannel(localInputs.type)) {
      settings.vertex_key_type = getServiceAccountKeyType(
        localInputs.type,
        localInputs.vertex_key_type,
      );
    } else if ('vertex_key_type' in settings) {
      delete settings.vertex_key_type;
    }

    const customModelListUrl = String(
      localInputs.custom_model_list_url || '',
    ).trim();
    if (customModelListUrl) {
      settings.custom_model_list_url = customModelListUrl;
    } else {
      delete settings.custom_model_list_url;
    }

    if (localInputs.type === MODAL_CHANNEL_TYPE) {
      settings.modal_keepalive_enabled =
        localInputs.modal_keepalive_enabled === true;
      const keepaliveInterval = Number(
        localInputs.modal_keepalive_interval_seconds,
      );
      settings.modal_keepalive_interval_seconds =
        Number.isFinite(keepaliveInterval) && keepaliveInterval >= 1
          ? Math.trunc(keepaliveInterval)
          : 30;
    } else {
      delete settings.modal_keepalive_enabled;
      delete settings.modal_keepalive_interval_seconds;
    }

    // type === 1 (OpenAI) 或 type === 14 (Claude): 设置字段透传控制（显式保存布尔值）
    if (localInputs.type === 1 || localInputs.type === 14) {
      settings.allow_service_tier = localInputs.allow_service_tier === true;
      // 仅 OpenAI 渠道需要 store / safety_identifier / include_obfuscation
      if (localInputs.type === 1) {
        settings.disable_store = localInputs.disable_store === true;
        settings.allow_safety_identifier =
          localInputs.allow_safety_identifier === true;
        settings.allow_include_obfuscation =
          localInputs.allow_include_obfuscation === true;
      }
      if (localInputs.type === 14) {
        settings.allow_inference_geo = localInputs.allow_inference_geo === true;
        settings.allow_speed = localInputs.allow_speed === true;
        settings.claude_beta_query = localInputs.claude_beta_query === true;
      }
    }
    if (localInputs.type === 48) {
      settings.xai_codex_compatibility_enabled =
        localInputs.xai_codex_compatibility_enabled === true;
    } else if ('xai_codex_compatibility_enabled' in settings) {
      delete settings.xai_codex_compatibility_enabled;
    }
    if (localInputs.type === 24) {
      settings.remove_gif_images_enabled =
        localInputs.remove_gif_images_enabled === true;
    } else if ('remove_gif_images_enabled' in settings) {
      delete settings.remove_gif_images_enabled;
    }
    if (localInputs.type === MISTRAL_CONSOLE_CHANNEL_TYPE) {
      settings.mistral_console_code_interpreter_enabled =
        localInputs.mistral_console_code_interpreter_enabled === true;
      settings.mistral_console_image_generation_enabled =
        localInputs.mistral_console_image_generation_enabled === true;
      settings.mistral_console_web_search_enabled =
        localInputs.mistral_console_web_search_enabled === true;
    } else {
      delete settings.mistral_console_code_interpreter_enabled;
      delete settings.mistral_console_image_generation_enabled;
      delete settings.mistral_console_web_search_enabled;
    }
    if ([63, 64].includes(localInputs.type)) {
      settings.opencode_client_headers_enabled =
        localInputs.opencode_client_headers_enabled !== false;
    } else {
      delete settings.opencode_client_headers_enabled;
    }
    if (isRoot()) {
      settings.conversation_log_enabled =
        localInputs.conversation_log_enabled === true;
    }

    settings.upstream_model_update_check_enabled =
      localInputs.upstream_model_update_check_enabled === true;
    settings.upstream_model_update_auto_sync_enabled =
      settings.upstream_model_update_check_enabled &&
      localInputs.upstream_model_update_auto_sync_enabled === true;
    settings.upstream_model_update_ignored_models = Array.from(
      new Set(
        String(localInputs.upstream_model_update_ignored_models || '')
          .split(',')
          .map((model) => model.trim())
          .filter(Boolean),
      ),
    );
    if (
      !Array.isArray(settings.upstream_model_update_last_detected_models) ||
      (!settings.upstream_model_update_check_enabled &&
        !settings.opencode_auto_sync_free_models_enabled &&
        !settings.openrouter_auto_sync_free_and_alpha_models_enabled &&
        !settings.kilo_auto_sync_free_models_enabled &&
        !(
          localInputs.type === CLINE_CHANNEL_TYPE &&
          settings.cline_auto_sync_free_models_enabled !== false
        ))
    ) {
      settings.upstream_model_update_last_detected_models = [];
    }
    if (typeof settings.upstream_model_update_last_check_time !== 'number') {
      settings.upstream_model_update_last_check_time = 0;
    }

    if (localInputs.type === 3) {
      // Discovery fields are controlled inputs outside Semi Form's registered fields.
      settings.azure_resource_id = (inputs.azure_resource_id || '').trim();
      settings.azure_region = inputs.azure_region || '';
      settings.azure_region_source = inputs.azure_region_source || '';
      settings.azure_auto_model_mapping = inputs.azure_auto_model_mapping !== false;
      try {
        settings.azure_deployment_models =
          JSON.parse(inputs.settings || '{}').azure_deployment_models || {};
      } catch {
        settings.azure_deployment_models = {};
      }
    }
    localInputs.settings = JSON.stringify(settings);
    delete localInputs.azure_resource_id;
    delete localInputs.azure_region;
    delete localInputs.azure_region_source;
    delete localInputs.azure_auto_model_mapping;

    // 清理不需要发送到后端的字段
    delete localInputs.force_format;
    delete localInputs.thinking_to_content;
    delete localInputs.model_mapping_full_enabled;
    delete localInputs.keyword_redirect_enabled;
    delete localInputs.keyword_redirect_rules;
    delete localInputs.show_error_details;
    delete localInputs.stream_only;
    delete localInputs.proxy;
    delete localInputs.pass_through_body_enabled;
    delete localInputs.system_prompt;
    delete localInputs.system_prompt_override;
    delete localInputs.rpm_protection_enabled;
    delete localInputs.rpm_limit;
    delete localInputs.rpm_protection_threshold_percent;
    delete localInputs.rpm_ramp_minutes;
    delete localInputs.is_enterprise_account;
    // 顶层的 vertex_key_type 不应发送给后端
    delete localInputs.vertex_key_type;
    // 顶层的 aws_key_type 不应发送给后端
    delete localInputs.aws_key_type;
    // 清理字段透传控制的临时字段
    delete localInputs.allow_service_tier;
    delete localInputs.disable_store;
    delete localInputs.allow_safety_identifier;
    delete localInputs.allow_include_obfuscation;
    delete localInputs.remove_gif_images_enabled;
    delete localInputs.mistral_console_code_interpreter_enabled;
    delete localInputs.mistral_console_image_generation_enabled;
    delete localInputs.mistral_console_web_search_enabled;
    delete localInputs.opencode_client_headers_enabled;
    delete localInputs.opencode_auto_sync_free_models_enabled;
    delete localInputs.conversation_log_enabled;
    delete localInputs.allow_inference_geo;
    delete localInputs.allow_speed;
    delete localInputs.claude_beta_query;
    delete localInputs.xai_codex_compatibility_enabled;
    delete localInputs.custom_model_list_url;
    delete localInputs.modal_keepalive_enabled;
    delete localInputs.modal_keepalive_interval_seconds;
    delete localInputs.openrouter_auto_sync_free_and_alpha_models_enabled;
    delete localInputs.openrouter_free_model_name_simplification_enabled;
    delete localInputs.kilo_anonymous_enabled;
    delete localInputs.kilo_auto_sync_free_models_enabled;
    delete localInputs.kilo_free_model_name_simplification_enabled;
    delete localInputs.cline_auto_sync_free_models_enabled;
    delete localInputs.upstream_model_update_check_enabled;
    delete localInputs.upstream_model_update_auto_sync_enabled;
    delete localInputs.upstream_model_update_last_check_time;
    delete localInputs.upstream_model_update_last_detected_models;
    delete localInputs.upstream_model_update_ignored_models;

    let res;
    if (
      localInputs.retry_times === '' ||
      localInputs.retry_times === undefined ||
      localInputs.retry_times === null
    ) {
      localInputs.retry_times = null;
    } else {
      const parsedRetryTimes = Number(localInputs.retry_times);
      localInputs.retry_times = Number.isFinite(parsedRetryTimes)
        ? Math.max(0, Math.trunc(parsedRetryTimes))
        : null;
    }
    if (
      localInputs.daily_success_limit === '' ||
      localInputs.daily_success_limit === undefined ||
      localInputs.daily_success_limit === null
    ) {
      localInputs.daily_success_limit = 0;
    } else {
      const parsedDailySuccessLimit = Number(localInputs.daily_success_limit);
      localInputs.daily_success_limit = Number.isFinite(parsedDailySuccessLimit)
        ? Math.max(0, Math.trunc(parsedDailySuccessLimit))
        : 0;
    }
    localInputs.auto_ban = localInputs.auto_ban ? 1 : 0;
    const preserveClineModels =
      isEdit &&
      localInputs.type === CLINE_CHANNEL_TYPE &&
      localInputs.models.length === initialModelsRef.current.length &&
      localInputs.models.every(
        (model, index) => model === initialModelsRef.current[index],
      );
    localInputs.models = localInputs.models.join(',');
    localInputs.group = (localInputs.groups || []).join(',');
    if (preserveClineModels) {
      // Background sync may have updated the list while this form was open.
      delete localInputs.models;
    }
    if (
      isEdit &&
      localInputs.type === CLINE_CHANNEL_TYPE &&
      (localInputs.model_mapping || '').trim() ===
        (initialModelMappingRef.current || '').trim()
    ) {
      delete localInputs.model_mapping;
    }

    let mode = 'single';
    if (batch) {
      mode = multiToSingle ? 'multi_to_single' : 'batch';
    }

    if (isEdit) {
      res = await API.put(`/api/channel/`, {
        ...localInputs,
        id: parseInt(channelId),
        key_mode: isMultiKeyChannel ? keyMode : undefined, // 只在多key模式下传递
      });
    } else {
      res = await API.post(`/api/channel/`, {
        mode: mode,
        multi_key_mode: mode === 'multi_to_single' ? multiKeyMode : undefined,
        channel: localInputs,
      });
    }
    const { success, message } = res.data;
    if (success) {
      if (isEdit) {
        showSuccess(t('渠道更新成功！'));
      } else {
        showSuccess(t('渠道创建成功！'));
        setInputs(originInputs);
      }
      props.refresh();
      props.handleClose();
    } else {
      showError(message);
    }
  };

  // 密钥去重函数
  const deduplicateKeys = () => {
    const currentKey = formApiRef.current?.getValue('key') || inputs.key || '';

    if (!currentKey.trim()) {
      showInfo(t('请先输入密钥'));
      return;
    }

    // 按行分割密钥
    const keyLines = currentKey.split('\n');
    const beforeCount = keyLines.length;

    // 使用哈希表去重，保持原有顺序
    const keySet = new Set();
    const deduplicatedKeys = [];

    keyLines.forEach((line) => {
      const trimmedLine = line.trim();
      if (trimmedLine && !keySet.has(trimmedLine)) {
        keySet.add(trimmedLine);
        deduplicatedKeys.push(trimmedLine);
      }
    });

    const afterCount = deduplicatedKeys.length;
    const deduplicatedKeyText = deduplicatedKeys.join('\n');

    // 更新表单和状态
    if (formApiRef.current) {
      formApiRef.current.setValue('key', deduplicatedKeyText);
    }
    handleInputChange('key', deduplicatedKeyText);

    // 显示去重结果
    const message = t(
      '去重完成：去重前 {{before}} 个密钥，去重后 {{after}} 个密钥',
      {
        before: beforeCount,
        after: afterCount,
      },
    );

    if (beforeCount === afterCount) {
      showInfo(t('未发现重复密钥'));
    } else {
      showSuccess(message);
    }
  };

  const addCustomModels = () => {
    if (customModel.trim() === '') return;
    const modelArray = customModel.split(',').map((model) => model.trim());

    let localModels = [...inputs.models];
    let localModelOptions = [...modelOptions];
    const addedModels = [];

    modelArray.forEach((model) => {
      if (model && !localModels.includes(model)) {
        localModels.push(model);
        localModelOptions.push({
          key: model,
          label: model,
          value: model,
        });
        addedModels.push(model);
      }
    });

    setModelOptions(localModelOptions);
    setCustomModel('');
    handleInputChange('models', localModels);

    if (addedModels.length > 0) {
      showSuccess(
        t('已新增 {{count}} 个模型：{{list}}', {
          count: addedModels.length,
          list: addedModels.join(', '),
        }),
      );
    } else {
      showInfo(t('未发现新增模型'));
    }
  };

  const batchAllowed = (!isEdit || isMultiKeyChannel) && inputs.type !== 57 && !isKiloAnonymous;
  const batchExtra = batchAllowed ? (
    <Space>
      {!isEdit && (
        <Checkbox
          disabled={isEdit}
          checked={batch}
          onChange={(e) => {
            const checked = e.target.checked;

            if (!checked && vertexFileList.length > 1) {
              Modal.confirm({
                title: t('切换为单密钥模式'),
                content: t(
                  '将仅保留第一个密钥文件，其余文件将被移除，是否继续？',
                ),
                onOk: () => {
                  const firstFile = vertexFileList[0];
                  const firstKey = vertexKeys[0] ? [vertexKeys[0]] : [];

                  setVertexFileList([firstFile]);
                  setVertexKeys(firstKey);

                  formApiRef.current?.setValue('vertex_files', [firstFile]);
                  setInputs((prev) => ({ ...prev, vertex_files: [firstFile] }));

                  setBatch(false);
                  setMultiToSingle(false);
                  setMultiKeyMode('random');
                },
                onCancel: () => {
                  setBatch(true);
                },
                centered: true,
              });
              return;
            }

            setBatch(checked);
            if (!checked) {
              setMultiToSingle(false);
              setMultiKeyMode('random');
            } else {
              // 批量模式下禁用手动输入，并清空手动输入的内容
              setUseManualInput(false);
              if (isServiceAccountChannel(inputs.type)) {
                // 清空手动输入的密钥内容
                if (formApiRef.current) {
                  formApiRef.current.setValue('key', '');
                }
                handleInputChange('key', '');
              }
            }
          }}
        >
          {t('批量创建')}
        </Checkbox>
      )}
      {batch && (
        <>
          <Checkbox
            disabled={isEdit}
            checked={multiToSingle}
            onChange={() => {
              setMultiToSingle((prev) => {
                const nextValue = !prev;
                setInputs((prevInputs) => {
                  const newInputs = { ...prevInputs };
                  if (nextValue) {
                    newInputs.multi_key_mode = multiKeyMode;
                  } else {
                    delete newInputs.multi_key_mode;
                  }
                  return newInputs;
                });
                return nextValue;
              });
            }}
          >
            {t('密钥聚合模式')}
          </Checkbox>

          {!isServiceAccountChannel(inputs.type) && (
            <Button
              size='small'
              type='tertiary'
              theme='outline'
              onClick={deduplicateKeys}
              style={{ textDecoration: 'underline' }}
            >
              {t('密钥去重')}
            </Button>
          )}
        </>
      )}
    </Space>
  ) : null;

  const channelOptionList = useMemo(
    () =>
      CHANNEL_OPTIONS.map((opt) => ({
        ...opt,
        // 保持 label 为纯文本以支持搜索
        label: opt.label,
      })),
    [],
  );

  const renderChannelOption = (renderProps) => {
    const {
      disabled,
      selected,
      label,
      value,
      focused,
      className,
      style,
      onMouseEnter,
      onClick,
      ...rest
    } = renderProps;

    const searchWords = channelSearchValue ? [channelSearchValue] : [];

    // 构建样式类名
    const optionClassName = [
      'flex items-center gap-3 px-3 py-2 transition-all duration-200 rounded-lg mx-2 my-1',
      focused && 'bg-blue-50 shadow-sm',
      selected &&
        'bg-blue-100 text-blue-700 shadow-lg ring-2 ring-blue-200 ring-opacity-50',
      disabled && 'opacity-50 cursor-not-allowed',
      !disabled && 'hover:bg-gray-50 hover:shadow-md cursor-pointer',
      className,
    ]
      .filter(Boolean)
      .join(' ');

    return (
      <div
        style={style}
        className={optionClassName}
        onClick={() => !disabled && onClick()}
        onMouseEnter={(e) => onMouseEnter()}
      >
        <div className='flex items-center gap-3 w-full'>
          <div className='flex-shrink-0 w-5 h-5 flex items-center justify-center'>
            {getChannelIcon(value)}
          </div>
          <div className='flex-1 min-w-0'>
            <Highlight
              sourceString={label}
              searchWords={searchWords}
              className='text-sm font-medium truncate'
            />
          </div>
          {selected && (
            <div className='flex-shrink-0 text-blue-600'>
              <svg
                width='16'
                height='16'
                viewBox='0 0 16 16'
                fill='currentColor'
              >
                <path d='M13.78 4.22a.75.75 0 010 1.06l-7.25 7.25a.75.75 0 01-1.06 0L2.22 9.28a.75.75 0 011.06-1.06L6 10.94l6.72-6.72a.75.75 0 011.06 0z' />
              </svg>
            </div>
          )}
        </div>
      </div>
    );
  };

  return (
    <>
      <SideSheet
        placement={isEdit ? 'right' : 'left'}
        title={
          <div className='flex items-center justify-between w-full'>
            <Space>
              <Tag color='blue' shape='circle'>
                {isEdit ? t('编辑') : t('新建')}
              </Tag>
              <Title heading={4} className='m-0'>
                {isEdit ? t('更新渠道信息') : t('创建新的渠道')}
              </Title>
            </Space>
            {!isEdit && (
              <Button
                size='small'
                type='tertiary'
                className='ec-dbcd0a3c01b55203 shrink-0'
                icon={<IconBolt />}
                onClick={pasteFromClipboard}
              >
                {t('从剪贴板粘贴配置')}
              </Button>
            )}
          </div>
        }
        bodyStyle={{ padding: '0' }}
        visible={props.visible}
        width={isMobile ? '100%' : 600}
        footer={
          <div className='flex justify-end items-center gap-2'>
            <Button
              theme='solid'
              onClick={() => formApiRef.current?.submitForm()}
              icon={<IconSave />}
            >
              {t('提交')}
            </Button>
            <Button
              theme='light'
              type='primary'
              onClick={handleCancel}
              icon={<IconClose />}
            >
              {t('取消')}
            </Button>
          </div>
        }
        closeIcon={null}
        onCancel={() => handleCancel()}
      >
        <Form
          key={isEdit ? 'edit' : 'new'}
          initValues={originInputs}
          getFormApi={(api) => (formApiRef.current = api)}
          onSubmit={submit}
        >
          {() => {
            const advancedSettingsContent = (
              <div className='space-y-4'>
                {/* Upstream Model Management Section */}
                {MODEL_FETCHABLE_CHANNEL_TYPES.has(inputs.type) && (
                <div className='pb-3 border-b border-gray-100'>
                  <Text className='text-sm font-medium text-gray-500 mb-3 block'>
                    {t('上游模型管理')}
                  </Text>
                  {inputs.type === 63 && (
                    <Form.Switch
                      field='opencode_auto_sync_free_models_enabled'
                      label={t('自动更新 OpenCode 免费模型列表')}
                      checkedText={t('开')}
                      uncheckedText={t('关')}
                      onChange={(value) =>
                        handleChannelOtherSettingsChange(
                          'opencode_auto_sync_free_models_enabled',
                          value,
                        )
                      }
                      extraText={t(
                        '默认关闭，开启后定时增删 OpenCode Zen 的免费对话模型，保留其他模型和手动映射；不自动加入 JEV 等非对话模型，站内计费使用现有定价。',
                      )}
                    />
                  )}

                  {inputs.type === CLINE_CHANNEL_TYPE && (
                    <Form.Switch
                      field='cline_auto_sync_free_models_enabled'
                      label={t('自动更新 Cline 免费模型列表')}
                      checkedText={t('开')}
                      uncheckedText={t('关')}
                      onChange={(value) =>
                        handleChannelOtherSettingsChange(
                          'cline_auto_sync_free_models_enabled',
                          value,
                        )
                      }
                      extraText={t(
                        '默认开启，自动增删 Cline 官方免费专区模型，保留其他手动模型和映射；站内计费使用现有定价。',
                      )}
                    />
                  )}
                  {inputs.type === KILO_CHANNEL_TYPE && (
                    <>
                      <Form.Switch
                        field='kilo_auto_sync_free_models_enabled'
                        label={t('自动维护 Kilo 免费模型')}
                        checkedText={t('开')}
                        uncheckedText={t('关')}
                        onChange={(value) =>
                          handleChannelOtherSettingsChange(
                            'kilo_auto_sync_free_models_enabled',
                            value,
                          )
                        }
                        extraText={t(
                          '按 Kilo 的免费标记自动增删模型，保留其他手动模型；站内计费仍使用现有定价。',
                        )}
                      />
                      <Form.Switch
                        field='kilo_free_model_name_simplification_enabled'
                        label={t('简化 Kilo 免费模型名称')}
                        checkedText={t('开')}
                        uncheckedText={t('关')}
                        disabled={!inputs.kilo_auto_sync_free_models_enabled}
                        onChange={(value) =>
                          handleChannelOtherSettingsChange(
                            'kilo_free_model_name_simplification_enabled',
                            value,
                          )
                        }
                        extraText={t(
                          '将 provider/model:free 简化为 model 并添加重定向；免费路由模型保持原名，名称冲突时保留完整名称。',
                        )}
                      />
                    </>
                  )}
                  {inputs.type === 20 && (
                    <Form.Switch
                      field='openrouter_auto_sync_free_and_alpha_models_enabled'
                      label={t('自动维护 OpenRouter 免费及 Alpha 测试模型')}
                      checkedText={t('开')}
                      uncheckedText={t('关')}
                      onChange={(value) =>
                        handleChannelOtherSettingsChange(
                          'openrouter_auto_sync_free_and_alpha_models_enabled',
                          value,
                        )
                      }
                      extraText={t(
                        '开启后自动增删以 :free 结尾的模型、openrouter/free 及以 -alpha 结尾的测试模型（不限提供商前缀），并保留其他模型',
                      )}
                    />
                  )}
                  {inputs.type === 20 && (
                    <Form.Switch
                      field='openrouter_free_model_name_simplification_enabled'
                      label={t('简化 OpenRouter 免费模型名称')}
                      checkedText={t('开')}
                      uncheckedText={t('关')}
                      disabled={
                        !inputs.openrouter_auto_sync_free_and_alpha_models_enabled
                      }
                      onChange={(value) =>
                        handleChannelOtherSettingsChange(
                          'openrouter_free_model_name_simplification_enabled',
                          value,
                        )
                      }
                      extraText={t(
                        '将 provider/model:free 简化为 model 并自动添加模型重定向；openrouter/free 和 Alpha 测试模型保持原名，名称冲突时保留完整模型名',
                      )}
                    />
                  )}
                  <Form.Switch
                    field='upstream_model_update_check_enabled'
                    label={t('是否检测上游模型更新')}
                    checkedText={t('开')}
                    uncheckedText={t('关')}
                    disabled={
                      isManagedFreeSync ||
                      (inputs.type === XFYUN_MAAS_CHANNEL_TYPE &&
                        !inputs.custom_model_list_url?.trim())
                    }
                    onChange={(value) =>
                      handleChannelOtherSettingsChange(
                        'upstream_model_update_check_enabled',
                        value,
                      )
                    }
                    extraText={t(
                      isManagedFreeSync
                        ? inputs.type === 63
                          ? 'OpenCode 免费模型同步已开启，全部模型巡检设置暂时停用'
                          : inputs.type === CLINE_CHANNEL_TYPE
                          ? 'Cline 免费模型同步已开启，全部模型巡检设置暂时停用'
                          : inputs.type === KILO_CHANNEL_TYPE
                          ? 'Kilo 免费模型同步已开启，全部模型巡检设置暂时停用'
                          : 'OpenRouter 免费及 Alpha 测试模型同步已开启，全部模型巡检设置暂时停用'
                        : '开启后由后端定时任务检测该渠道上游模型变化',
                    )}
                  />
                  <Form.Switch
                    field='upstream_model_update_auto_sync_enabled'
                    label={t('是否自动同步上游模型更新')}
                    checkedText={t('开')}
                    uncheckedText={t('关')}
                    disabled={
                      !inputs.upstream_model_update_check_enabled ||
                      isManagedFreeSync
                    }
                    onChange={(value) =>
                      handleChannelOtherSettingsChange('upstream_model_update_auto_sync_enabled', value)
                    }
                    extraText={t('开启后检测到新增模型会自动加入当前渠道模型列表')}
                  />
                  <Form.Input
                    field='upstream_model_update_ignored_models'
                    label={t('已忽略模型')}
                    placeholder={t(
                      '例如：gpt-4.1-nano,regex:^claude-.*$,regex:^sora-.*$',
                    )}
                    extraText={t(
                      '支持精确匹配；使用 regex: 开头可按正则匹配。',
                    )}
                    onChange={(value) =>
                      handleInputChange(
                        'upstream_model_update_ignored_models',
                        value,
                      )
                    }
                    showClear
                  />
                  <div className='text-xs text-gray-500 mb-2'>
                    {t('上次检测时间')}:&nbsp;
                    {formatUnixTime(
                      inputs.upstream_model_update_last_check_time,
                    )}
                  </div>
                  <div className='text-xs text-gray-500 mb-3'>
                    {t('上次检测到可加入模型')}:&nbsp;
                    {upstreamDetectedModels.length === 0 ? (
                      t('暂无')
                    ) : (
                      <>
                        <Tooltip
                          position='topLeft'
                          content={
                            <div className='max-w-[640px] break-all text-xs leading-5'>
                              {upstreamDetectedModels.join(', ')}
                            </div>
                          }
                        >
                          <span className='cursor-help break-all'>
                            {upstreamDetectedModelsPreview.join(', ')}
                          </span>
                        </Tooltip>
                        <span className='ml-1 text-gray-400'>
                          {upstreamDetectedModelsOmittedCount > 0
                            ? t('（共 {{total}} 个，省略 {{omit}} 个）', {
                                total: upstreamDetectedModels.length,
                                omit: upstreamDetectedModelsOmittedCount,
                              })
                            : t('（共 {{total}} 个）', {
                                total: upstreamDetectedModels.length,
                              })}
                        </span>
                      </>
                    )}
                  </div>
                </div>
                )}

                {/* Request Config Section */}
                <div className='py-3 border-b border-gray-100'>
                  <Text className='text-sm font-medium text-gray-500 mb-3 block'>
                    {t('请求配置')}
                  </Text>

                  <div className='mb-4'>
                    <div className='flex items-center justify-between gap-2 mb-1'>
                      <Text className='text-sm font-medium'>{t('参数覆盖')}</Text>
                      <Space>
                        <Button
                          size='small'
                          type='primary'
                          icon={<IconCode size={14} />}
                          onClick={() => setParamOverrideEditorVisible(true)}
                        >
                          {t('可视化编辑')}
                        </Button>
                        <Dropdown
                          trigger='click'
                          position='bottomRight'
                          menu={[
                            { node: 'item', name: t('填充新模板'), onClick: () => applyParamOverrideTemplate('operations', 'fill') },
                            { node: 'item', name: t('填充旧模板'), onClick: () => applyParamOverrideTemplate('legacy', 'fill') },
                            { node: 'item', name: t('清空'), onClick: clearParamOverride },
                          ]}
                        >
                          <Button size='small' type='tertiary'>
                            {t('更多')} <IconChevronDown size={12} />
                          </Button>
                        </Dropdown>
                      </Space>
                    </div>
                    <Text type='tertiary' size='small'>
                      {t('此项可选，用于覆盖请求参数。不支持覆盖 stream 参数')}
                    </Text>
                    <div
                      className='mt-2 rounded-xl p-3'
                      style={{
                        backgroundColor: 'var(--semi-color-fill-0)',
                        border: '1px solid var(--semi-color-fill-2)',
                      }}
                    >
                      <div className='flex items-center justify-between mb-2'>
                        <Tag color={paramOverrideMeta.tagColor}>
                          {paramOverrideMeta.tagLabel}
                        </Tag>
                        <Button
                          size='small'
                          icon={<IconCopy />}
                          type='tertiary'
                          onClick={copyParamOverrideJson}
                        >
                          {t('复制')}
                        </Button>
                      </div>
                      <pre className='mb-0 text-xs leading-5 whitespace-pre-wrap break-all max-h-56 overflow-auto'>
                        {paramOverrideMeta.preview}
                      </pre>
                    </div>
                  </div>

                  <Form.TextArea
                    field='header_override'
                    label={t('请求头覆盖')}
                    placeholder={
                      t('此项可选，用于覆盖请求头参数') +
                      '\n' +
                      t('格式示例：') +
                      '\n{\n  "User-Agent": "Mozilla/5.0 ...",\n  "Authorization": "Bearer {api_key}"\n}'
                    }
                    autosize
                    onChange={(value) =>
                      handleInputChange('header_override', value)
                    }
                    extraText={
                      <div className='flex flex-col gap-1'>
                        <div className='flex gap-2 flex-wrap items-center'>
                          <Text
                            className='!text-semi-color-primary cursor-pointer'
                            onClick={() =>
                              handleInputChange(
                                'header_override',
                                JSON.stringify({ '*': true, 're:^X-Trace-.*$': true, 'X-Foo': '{client_header:X-Foo}', Authorization: 'Bearer {api_key}', 'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/139.0.0.0 Safari/537.36 Edg/139.0.0.0' }, null, 2),
                              )
                            }
                          >
                            {t('填入模板')}
                          </Text>
                          <Text
                            className='!text-semi-color-primary cursor-pointer'
                            onClick={() =>
                              handleInputChange('header_override', JSON.stringify({ '*': true }, null, 2))
                            }
                          >
                            {t('填入透传模版')}
                          </Text>
                          <Text
                            className='!text-semi-color-primary cursor-pointer'
                            onClick={() => formatJsonField('header_override')}
                          >
                            {t('格式化')}
                          </Text>
                        </div>
                        <div>
                          <Text type='tertiary' size='small'>
                            {t('支持变量：')}
                          </Text>
                          <div className='text-xs text-tertiary ml-2'>
                            <div>
                              {t('渠道密钥')}: {'{api_key}'}
                            </div>
                          </div>
                        </div>
                      </div>
                    }
                    showClear
                  />
                  <JSONEditor
                    key={`status_code_mapping-${isEdit ? channelId : 'new'}`}
                    field='status_code_mapping'
                    label={t('状态码复写')}
                    placeholder={
                      t('此项可选，用于复写返回的状态码，仅影响本地判断，不修改返回到上游的状态码，比如将claude渠道的400错误复写为500（用于重试），请勿滥用该功能，例如：') +
                      '\n' +
                      JSON.stringify(STATUS_CODE_MAPPING_EXAMPLE, null, 2)
                    }
                    value={inputs.status_code_mapping || ''}
                    onChange={(value) =>
                      handleInputChange('status_code_mapping', value)
                    }
                    template={STATUS_CODE_MAPPING_EXAMPLE}
                    templateLabel={t('填入模板')}
                    editorType='keyValue'
                    formApi={formApiRef.current}
                    extraText={t('键为原状态码，值为要复写的状态码，仅影响本地判断')}
                  />
                </div>

                {/* Channel Behavior Section */}
                <div className='py-3 border-b border-gray-100'>
                  <Text className='text-sm font-medium text-gray-500 mb-3 block'>
                    {t('渠道行为')}
                  </Text>

                  <Form.Input
                    field='tag'
                    label={t('渠道标签')}
                    placeholder={t('渠道标签')}
                    showClear
                    onChange={(value) => handleInputChange('tag', value)}
                  />
                  <Form.TextArea
                    field='remark'
                    label={t('备注')}
                    placeholder={t('请输入备注（仅管理员可见）')}
                    maxLength={255}
                    showClear
                    onChange={(value) => handleInputChange('remark', value)}
                  />

                  <Row gutter={12}>
                    <Col xs={24} sm={6}>
                      <Form.InputNumber
                        field='priority'
                        label={t('渠道优先级')}
                        placeholder={t('渠道优先级')}
                        min={0}
                        onNumberChange={(value) => handleInputChange('priority', value)}
                        style={{ width: '100%' }}
                      />
                    </Col>
                    <Col xs={24} sm={6}>
                      <Form.InputNumber
                        field='weight'
                        label={t('渠道权重')}
                        placeholder={t('渠道权重')}
                        min={0}
                        onNumberChange={(value) => handleInputChange('weight', value)}
                        style={{ width: '100%' }}
                      />
                    </Col>
                    <Col xs={24} sm={6}>
                      <Form.InputNumber
                        field='retry_times'
                        label={t('失败重试次数')}
                        placeholder={t('留空继承全局')}
                        min={0}
                        precision={0}
                        onNumberChange={(value) =>
                          handleInputChange(
                            'retry_times',
                            value === undefined || value === null || value === ''
                              ? null
                              : Math.max(0, Math.trunc(value)),
                          )
                        }
                        style={{ width: '100%' }}
                        extraText={t('留空使用全局失败重试次数，填 0 表示失败后不重试')}
                      />
                    </Col>
                    <Col xs={24} sm={6}>
                      <Form.InputNumber
                        field='daily_success_limit'
                        label={t('每日成功次数限额')}
                        placeholder={t('每日成功次数限额')}
                        min={0}
                        precision={0}
                        onNumberChange={(value) =>
                          handleInputChange(
                            'daily_success_limit',
                            value === undefined || value === null || value === ''
                              ? 0
                              : Math.max(0, Math.trunc(value)),
                          )
                        }
                        style={{ width: '100%' }}
                        extraText={t('填 0 或留空表示无限额')}
                      />
                    </Col>
                  </Row>

                  <Form.Switch
                    field='stream_only'
                    label={t('只允许流式请求')}
                    checkedText={t('开')}
                    uncheckedText={t('关')}
                    onChange={(value) =>
                      handleChannelSettingsChange('stream_only', value)
                    }
                    extraText={t(
                      '开启后，该渠道仅接受流式请求，非流式请求将直接返回 403，不支持流式的接口也将无法使用。',
                    )}
                  />

                  <div className='mt-4 mb-2 text-sm font-medium text-gray-700'>
                    {t('RPM 动态保护')}
                  </div>
                  <Form.Switch
                    field='rpm_protection_enabled'
                    label={t('启用 RPM 保护')}
                    checkedText={t('开')}
                    uncheckedText={t('关')}
                    onChange={(value) =>
                      handleInputChange('rpm_protection_enabled', value)
                    }
                    extraText={t(
                      '限制渠道最近 60 秒内的真实上游调用次数，并在上游返回 429 时动态降载',
                    )}
                  />
                  <Row gutter={12}>
                    <Col xs={24} sm={8}>
                      <Form.InputNumber
                        field='rpm_limit'
                        label={t('RPM 上限')}
                        min={0}
                        precision={0}
                        disabled={!inputs.rpm_protection_enabled}
                        onNumberChange={(value) =>
                          handleInputChange(
                            'rpm_limit',
                            value === undefined ||
                              value === null ||
                              value === ''
                              ? 0
                              : Math.max(0, Math.trunc(value)),
                          )
                        }
                        style={{ width: '100%' }}
                        extraText={t('填 0 表示不限制')}
                      />
                    </Col>
                    <Col xs={24} sm={8}>
                      <Form.InputNumber
                        field='rpm_protection_threshold_percent'
                        label={t('保护阈值（%）')}
                        min={1}
                        max={100}
                        precision={0}
                        disabled={!inputs.rpm_protection_enabled}
                        onNumberChange={(value) =>
                          handleInputChange(
                            'rpm_protection_threshold_percent',
                            value === undefined ||
                              value === null ||
                              value === ''
                              ? 60
                              : Math.min(100, Math.max(1, Math.trunc(value))),
                          )
                        }
                        style={{ width: '100%' }}
                        extraText={t('收到上游 429 时的起始限额比例')}
                      />
                    </Col>
                    <Col xs={24} sm={8}>
                      <Form.InputNumber
                        field='rpm_ramp_minutes'
                        label={t('爬坡时间（分钟）')}
                        min={1}
                        precision={0}
                        disabled={!inputs.rpm_protection_enabled}
                        onNumberChange={(value) =>
                          handleInputChange(
                            'rpm_ramp_minutes',
                            value === undefined ||
                              value === null ||
                              value === ''
                              ? 5
                              : Math.max(1, Math.trunc(value)),
                          )
                        }
                        style={{ width: '100%' }}
                        extraText={t('动态降载后恢复到 RPM 上限所需时间')}
                      />
                    </Col>
                  </Row>

                  {inputs.type === 1 && (
                    <>
                      <div className='mt-4 mb-2 text-sm font-medium text-gray-700'>
                        {t('字段透传控制')}
                      </div>
                      <Form.Switch field='allow_service_tier' label={t('允许 service_tier 透传')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelOtherSettingsChange('allow_service_tier', value)} extraText={t('service_tier 字段用于指定服务层级，允许透传可能导致实际计费高于预期。默认关闭以避免额外费用')} />
                      <Form.Switch field='disable_store' label={t('禁用 store 透传')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelOtherSettingsChange('disable_store', value)} extraText={t('store 字段用于授权 OpenAI 存储请求数据以评估和优化产品。默认关闭，开启后可能导致 Codex 无法正常使用')} />
                      <Form.Switch field='allow_safety_identifier' label={t('允许 safety_identifier 透传')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelOtherSettingsChange('allow_safety_identifier', value)} extraText={t('safety_identifier 字段用于帮助 OpenAI 识别可能违反使用政策的应用程序用户。默认关闭以保护用户隐私')} />
                      <Form.Switch field='allow_include_obfuscation' label={t('允许 stream_options.include_obfuscation 透传')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelOtherSettingsChange('allow_include_obfuscation', value)} extraText={t('include_obfuscation 用于控制 Responses 流混淆字段。默认关闭以避免客户端关闭该安全保护')} />
                    </>
                  )}

                  {inputs.type === 14 && (
                    <>
                      <div className='mt-4 mb-2 text-sm font-medium text-gray-700'>
                        {t('字段透传控制')}
                      </div>
                      <Form.Switch field='allow_service_tier' label={t('允许 service_tier 透传')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelOtherSettingsChange('allow_service_tier', value)} extraText={t('service_tier 字段用于指定服务层级，允许透传可能导致实际计费高于预期。默认关闭以避免额外费用')} />
                      <Form.Switch field='allow_inference_geo' label={t('允许 inference_geo 透传')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelOtherSettingsChange('allow_inference_geo', value)} extraText={t('inference_geo 字段用于控制 Claude 数据驻留推理区域。默认关闭以避免未经授权透传地域信息')} />
                      <Form.Switch field='allow_speed' label={t('允许 speed 透传')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelOtherSettingsChange('allow_speed', value)} extraText={t('speed 字段用于控制 Claude 推理速度模式。默认关闭以避免意外切换到 fast 模式')} />
                    </>
                  )}
                </div>

                {/* Extra Settings Section */}
                <div className='pt-3'>
                  <Text className='text-sm font-medium text-gray-500 mb-3 block'>
                    {t('额外设置')}
                  </Text>

                  {inputs.type === 14 && (
                    <Form.Switch field='claude_beta_query' label={t('Claude 强制 beta=true')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelOtherSettingsChange('claude_beta_query', value)} extraText={t('开启后，该渠道请求 Claude 时将强制追加 ?beta=true（无需客户端手动传参）')} />
                  )}

                  {inputs.type === 48 && (
                    <Form.Switch field='xai_codex_compatibility_enabled' label={t('xAI Codex 兼容模式（按 User-Agent 触发）')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelOtherSettingsChange('xai_codex_compatibility_enabled', value)} extraText={t('开启后，仅当入口请求 User-Agent 包含 codex 时，将 Codex Responses 请求映射为 xAI 兼容格式；无法映射的字段会被清除。')} />
                  )}

                  {inputs.type === 24 && (
                    <Form.Switch
                      field='remove_gif_images_enabled'
                      label={t('移除 image/gif 图片')}
                      checkedText={t('开')}
                      uncheckedText={t('关')}
                      onChange={(value) =>
                        handleChannelOtherSettingsChange(
                          'remove_gif_images_enabled',
                          value,
                        )
                      }
                      extraText={t(
                        'Gemini 不支持 image/gif 输入。开启后将在发送前移除 GIF；此设置优先于请求体透传。',
                      )}
                    />
                  )}

                  {[63, 64].includes(inputs.type) && (
                    <Form.Switch
                      field='opencode_client_headers_enabled'
                      label={t('统一使用 OpenCode 客户端标识')}
                      checkedText={t('开')}
                      uncheckedText={t('关')}
                      onChange={(value) =>
                        handleChannelOtherSettingsChange(
                          'opencode_client_headers_enabled',
                          value,
                        )
                      }
                      extraText={t(
                        '默认开启，在请求头覆盖处理完成后统一使用 OpenCode 客户端身份，并生成会话标识。关闭后可自定义身份；鉴权和其他自定义头保持生效。',
                      )}
                    />
                  )}

                  {inputs.type === 63 && (
                    <div className='text-xs text-gray-500'>
                      {t(
                        'Zen 免费对话模型始终使用上游流式请求并补充必要的工具声明，保留调用方原有工具；全局或渠道请求体透传不会关闭此兼容处理。',
                      )}
                    </div>
                  )}

                  {inputs.type === MISTRAL_CONSOLE_CHANNEL_TYPE && (
                    <>
                      <div className='mt-4 mb-2 text-sm font-medium text-gray-700'>
                        {t('内置工具')}
                      </div>
                      <div className='mb-2 text-xs text-gray-500'>
                        {t('内置工具仅对支持的模型生效，不支持的模型会自动跳过。')}
                      </div>
                      <Form.Switch
                        field='mistral_console_code_interpreter_enabled'
                        label={t('启用代码解释器')}
                        checkedText={t('开')}
                        uncheckedText={t('关')}
                        onChange={(value) =>
                          handleChannelOtherSettingsChange(
                            'mistral_console_code_interpreter_enabled',
                            value,
                          )
                        }
                        extraText={t(
                          '允许模型运行代码进行计算、数据处理和文件分析，默认关闭。',
                        )}
                      />
                      <Form.Switch
                        field='mistral_console_image_generation_enabled'
                        label={t('启用图片生成')}
                        checkedText={t('开')}
                        uncheckedText={t('关')}
                        onChange={(value) =>
                          handleChannelOtherSettingsChange(
                            'mistral_console_image_generation_enabled',
                            value,
                          )
                        }
                        extraText={t(
                          '允许模型根据提示词生成图片，默认关闭。',
                        )}
                      />
                      <Form.Switch
                        field='mistral_console_web_search_enabled'
                        label={t('启用高级网页搜索')}
                        checkedText={t('开')}
                        uncheckedText={t('关')}
                        onChange={(value) =>
                          handleChannelOtherSettingsChange(
                            'mistral_console_web_search_enabled',
                            value,
                          )
                        }
                        extraText={t(
                          '允许模型搜索网页并获取最新信息，默认关闭。',
                        )}
                      />
                    </>
                  )}

                  {inputs.type === 1 && (
                    <Form.Switch field='force_format' label={t('强制格式化')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelSettingsChange('force_format', value)} extraText={t('强制将响应格式化为 OpenAI 标准格式（只适用于OpenAI渠道类型）')} />
                  )}

                  <Form.Switch field='thinking_to_content' label={t('思考内容转换')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelSettingsChange('thinking_to_content', value)} extraText={t('将 reasoning_content 转换为 <think> 标签拼接到内容中')} />
                  <Form.Switch field='show_error_details' label={t('显示详细错误信息')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelSettingsChange('show_error_details', value)} extraText={t('默认关闭。关闭后客户端仅收到错误码，避免泄露渠道或上游信息；原始错误仍保留在系统日志中。')} />
                  <Form.Switch field='pass_through_body_enabled' label={t('透传请求体')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelSettingsChange('pass_through_body_enabled', value)} extraText={t('启用请求体透传功能')} />
                  {isRoot() && (
                    <Form.Switch field='conversation_log_enabled' label={t('完整对话采集')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelOtherSettingsChange('conversation_log_enabled', value)} extraText={t('开启后将保存成功文本对话的请求体和响应体，用于蒸馏数据集导出。')} />
                  )}

                  <Form.Input field='proxy' label={t('代理地址')} placeholder={t('例如: socks5://user:pass@host:port')} onChange={(value) => handleChannelSettingsChange('proxy', value)} showClear extraText={t('用于配置网络代理，支持 socks5 协议')} />
                  <Form.Input
                    field='custom_model_list_url'
                    label={t('自定义模型列表 API')}
                    placeholder={t('例如：https://api.kilo.ai/api/gateway/models')}
                    onChange={(value) =>
                      handleChannelOtherSettingsChange(
                        'custom_model_list_url',
                        value,
                      )
                    }
                    showClear
                    extraText={t(
                      inputs.type === CLINE_CHANNEL_TYPE &&
                        inputs.cline_auto_sync_free_models_enabled !== false
                        ? '留空使用 Cline 官方免费目录；自定义接口须返回 free 数组，每项包含 id。'
                        : '留空使用默认模型列表接口，例如 {base_url}/v1/models',
                    )}
                  />

                  <Form.TextArea field='system_prompt' label={t('系统提示词')} placeholder={t('输入系统提示词，用户的系统提示词将优先于此设置')} onChange={(value) => handleChannelSettingsChange('system_prompt', value)} autosize showClear extraText={t('用户优先：如果用户在请求中指定了系统提示词，将优先使用用户的设置')} />
                  <Form.Switch field='system_prompt_override' label={t('系统提示词拼接')} checkedText={t('开')} uncheckedText={t('关')} onChange={(value) => handleChannelSettingsChange('system_prompt_override', value)} extraText={t('如果用户请求中包含系统提示词，则使用此设置拼接到用户的系统提示词前面')} />
                </div>
              </div>
            );

            return (
            <>
            <Spin spinning={loading}>
              <div className='p-2 space-y-3' ref={formContainerRef}>
                {!isEdit && clipboardConfig && (
                  <Banner
                    type='info'
                    className='ec-dbcd0a3c01b55203'
                    description={
                      <div className='flex items-center justify-between gap-2'>
                        <span>{t('检测到剪贴板中的连接信息')}</span>
                        <div className='flex gap-1'>
                          <Button
                            size='small'
                            theme='solid'
                            type='primary'
                            onClick={() => applyClipboardConfig(clipboardConfig)}
                          >
                            {t('自动填入')}
                          </Button>
                          <Button
                            size='small'
                            type='tertiary'
                            onClick={() => setClipboardConfig(null)}
                          >
                            {t('忽略')}
                          </Button>
                        </div>
                      </div>
                    }
                  />
                )}
                {/* Core Configuration Card - Always Visible */}
                <Card className='!rounded-2xl shadow-sm border-0'>
                  {/* Header */}
                  <div className='flex items-center mb-4'>
                    <Avatar
                      size='small'
                      color='blue'
                      className='mr-2 shadow-md'
                    >
                      <IconServer size={16} />
                    </Avatar>
                    <div>
                      <Text className='text-lg font-medium'>
                        {t('核心配置')}
                      </Text>
                      <div className='text-xs text-gray-600'>
                        {t('创建渠道所需的基本信息')}
                      </div>
                    </div>
                  </div>

                    {isIonetChannel && (
                      <Banner
                        type='info'
                        closeIcon={null}
                        className='mb-4 rounded-xl'
                        description={t(
                          '此渠道由 IO.NET 自动同步，类型、密钥和 API 地址已锁定。',
                        )}
                      >
                        <Space>
                          {ionetMetadata?.deployment_id && (
                            <Button
                              size='small'
                              theme='light'
                              type='primary'
                              icon={<IconGlobe />}
                              onClick={handleOpenIonetDeployment}
                            >
                              {t('查看关联部署')}
                            </Button>
                          )}
                        </Space>
                      </Banner>
                    )}

                    <Form.Select
                      field='type'
                      label={t('类型')}
                      placeholder={t('请选择渠道类型')}
                      rules={[{ required: true, message: t('请选择渠道类型') }]}
                      optionList={channelOptionList}
                      style={{ width: '100%' }}
                      filter={selectFilter}
                      autoClearSearchValue={false}
                      searchPosition='dropdown'
                      onSearch={(value) => setChannelSearchValue(value)}
                      renderOptionItem={renderChannelOption}
                      onChange={(value) => handleInputChange('type', value)}
                      disabled={isIonetLocked}
                    />

                    {inputs.type === 57 && (
                      <Banner
                        type='warning'
                        closeIcon={null}
                        className='mb-4 rounded-xl'
                        description={t(
                          '免责声明：仅限个人使用，请勿分发或共享任何凭证。该渠道存在前置条件与使用门槛，请在充分了解流程与风险后使用，并遵守 OpenAI 的相关条款与政策。相关凭证与配置仅限接入 Codex CLI 使用，不适用于其他客户端、平台或渠道。',
                        )}
                      />
                    )}

                    {inputs.type === 20 && (
                      <Form.Switch
                        field='is_enterprise_account'
                        label={t('是否为企业账户')}
                        checkedText={t('是')}
                        uncheckedText={t('否')}
                        onChange={(value) => {
                          setIsEnterpriseAccount(value);
                          handleInputChange('is_enterprise_account', value);
                        }}
                        extraText={t(
                          '企业账户为特殊返回格式，需要特殊处理，如果非企业账户，请勿勾选',
                        )}
                        initValue={inputs.is_enterprise_account}
                      />
                    )}

                    <Form.Input
                      field='name'
                      label={t('名称')}
                      placeholder={t('请为渠道命名')}
                      rules={[{ required: true, message: t('请为渠道命名') }]}
                      showClear
                      onChange={(value) => handleInputChange('name', value)}
                      autoComplete='new-password'
                    />

                    {inputs.type === KILO_CHANNEL_TYPE && (
                      <Form.Switch
                        field='kilo_anonymous_enabled'
                        label={t('Kilo 匿名调用')}
                        checkedText={t('开')}
                        uncheckedText={t('关')}
                        disabled={isEdit && isMultiKeyChannel && !isKiloAnonymous}
                        onChange={(value) => {
                          handleChannelOtherSettingsChange(
                            'kilo_anonymous_enabled',
                            value,
                          );
                          if (value) {
                            setBatch(false);
                            setMultiToSingle(false);
                          }
                        }}
                        extraText={t(
                          '匿名模式无需密钥，仅适用于上游允许匿名访问的免费模型；关闭后使用已保存或新填写的密钥。',
                        )}
                      />
                    )}
                    {inputs.type === 33 && (
                      <>
                        <Form.Select
                          field='aws_key_type'
                          label={t('密钥格式')}
                          placeholder={t('请选择密钥格式')}
                          optionList={[
                            {
                              label: 'AccessKey / SecretAccessKey',
                              value: 'ak_sk',
                            },
                            { label: 'API Key', value: 'api_key' },
                            { label: t('临时凭证（STS）'), value: 'sts' },
                          ]}
                          style={{ width: '100%' }}
                          value={inputs.aws_key_type || 'ak_sk'}
                          onChange={(value) => {
                            handleChannelOtherSettingsChange(
                              'aws_key_type',
                              value,
                            );
                          }}
                          extraText={
                            inputs.aws_key_type === 'sts'
                              ? t(
                                  '临时凭证需要 AccessKey、SecretAccessKey 和 SessionToken；过期后需手动更新。Region 为 Bedrock 调用区域。',
                                )
                              : t(
                                  'AK/SK 模式：使用 AccessKey 和 SecretAccessKey；API Key 模式：使用 API Key',
                                )
                          }
                        />
                      </>
                    )}

                    {isVertexChannel(inputs.type) && (
                      <Form.Select
                        field='vertex_key_type'
                        label={t('密钥格式')}
                        placeholder={t('请选择密钥格式')}
                        optionList={[
                          { label: 'JSON', value: 'json' },
                          { label: 'API Key', value: 'api_key' },
                        ]}
                        style={{ width: '100%' }}
                        value={inputs.vertex_key_type || 'json'}
                        onChange={(value) => {
                          // 更新设置中的 vertex_key_type
                          handleChannelOtherSettingsChange(
                            'vertex_key_type',
                            value,
                          );
                          // 切换为 api_key 时，关闭批量与手动/文件切换，并清理已选文件
                          if (value === 'api_key') {
                            setBatch(false);
                            setUseManualInput(false);
                            setVertexKeys([]);
                            setVertexFileList([]);
                            if (formApiRef.current) {
                              formApiRef.current.setValue('vertex_files', []);
                            }
                          }
                        }}
                        extraText={
                          inputs.vertex_key_type === 'api_key'
                            ? t('API Key 模式下不支持批量创建')
                            : t('JSON 模式支持手动输入或上传服务账号 JSON')
                        }
                      />
                    )}
                    {batch ? (
                      isServiceAccountChannel(inputs.type) &&
                      getServiceAccountKeyType(
                        inputs.type,
                        inputs.vertex_key_type,
                      ) === 'json' ? (
                        <Form.Upload
                          field='vertex_files'
                          label={t('密钥文件 (.json)')}
                          accept='.json'
                          multiple
                          draggable
                          dragIcon={<IconBolt />}
                          dragMainText={t('点击上传文件或拖拽文件到这里')}
                          dragSubText={t('仅支持 JSON 文件，支持多文件')}
                          style={{ marginTop: 10 }}
                          uploadTrigger='custom'
                          beforeUpload={() => false}
                          onChange={handleVertexUploadChange}
                          fileList={vertexFileList}
                          rules={
                            isEdit
                              ? []
                              : [
                                  {
                                    required: true,
                                    message: t('请上传密钥文件'),
                                  },
                                ]
                          }
                          extraText={batchExtra}
                        />
                      ) : (
                        <Form.TextArea
                          field='key'
                          label={t('密钥')}
                          placeholder={
                            inputs.type === 33
                              ? inputs.aws_key_type === 'api_key'
                                ? t(
                                    '请输入 API Key，一行一个，格式：APIKey|Region',
                                  )
                                : inputs.aws_key_type === 'sts'
                                  ? t(
                                      '请输入临时凭证，一行一个，格式：AccessKey|SecretAccessKey|SessionToken|Region',
                                    )
                                  : t(
                                      '请输入密钥，一行一个，格式：AccessKey|SecretAccessKey|Region',
                                    )
                              : t('请输入密钥，一行一个')
                          }
                          rules={
                            isEdit
                              ? []
                              : [{ required: true, message: t('请输入密钥') }]
                          }
                          autosize
                          autoComplete='new-password'
                          onChange={(value) => handleInputChange('key', value)}
                          disabled={isIonetLocked}
                          extraText={
                            <div className='flex items-center gap-2 flex-wrap'>
                              {isEdit &&
                                isMultiKeyChannel &&
                                keyMode === 'append' && (
                                  <Text type='warning' size='small'>
                                    {t(
                                      '追加模式：新密钥将添加到现有密钥列表的末尾',
                                    )}
                                  </Text>
                                )}
                              {isEdit && (
                                <Button
                                  size='small'
                                  type='primary'
                                  theme='outline'
                                  onClick={handleShow2FAModal}
                                >
                                  {t('查看密钥')}
                                </Button>
                              )}
                              {batchExtra}
                            </div>
                          }
                          showClear
                        />
                      )
                    ) : (
                      <>
                        {inputs.type === 57 ? (
                          <>
                            <Form.TextArea
                              field='key'
                              label={
                                isEdit
                                  ? t('密钥（编辑模式下，保存的密钥不会显示）')
                                  : t('密钥')
                              }
                              placeholder={t(
                                '请输入 JSON 格式的 OAuth 凭据，例如：\n{\n  "access_token": "...",\n  "account_id": "..." \n}',
                              )}
                              rules={
                                isEdit
                                  ? []
                                  : [
                                      {
                                        required: true,
                                        message: t('请输入密钥'),
                                      },
                                    ]
                              }
                              autoComplete='new-password'
                              onChange={(value) =>
                                handleInputChange('key', value)
                              }
                              disabled={isIonetLocked}
                              extraText={
                                <div className='flex flex-col gap-2'>
                                  <Text type='tertiary' size='small'>
                                    {t(
                                      '仅支持 JSON 对象，必须包含 access_token 与 account_id',
                                    )}
                                  </Text>

                                  <Space wrap spacing='tight'>
                                    <Button
                                      size='small'
                                      type='primary'
                                      theme='outline'
                                      onClick={() =>
                                        setCodexOAuthModalVisible(true)
                                      }
                                      disabled={isIonetLocked}
                                    >
                                      {t('Codex 授权')}
                                    </Button>
                                    {isEdit && (
                                      <Button
                                        size='small'
                                        type='primary'
                                        theme='outline'
                                        onClick={handleRefreshCodexCredential}
                                        loading={codexCredentialRefreshing}
                                        disabled={isIonetLocked}
                                      >
                                        {t('刷新凭证')}
                                      </Button>
                                    )}
                                    <Button
                                      size='small'
                                      type='primary'
                                      theme='outline'
                                      onClick={() => formatJsonField('key')}
                                      disabled={isIonetLocked}
                                    >
                                      {t('格式化')}
                                    </Button>
                                    {isEdit && (
                                      <Button
                                        size='small'
                                        type='primary'
                                        theme='outline'
                                        onClick={handleShow2FAModal}
                                        disabled={isIonetLocked}
                                      >
                                        {t('查看密钥')}
                                      </Button>
                                    )}
                                    {batchExtra}
                                  </Space>
                                </div>
                              }
                              autosize
                              showClear
                            />

                            <CodexOAuthModal
                              visible={codexOAuthModalVisible}
                              onCancel={() => setCodexOAuthModalVisible(false)}
                              onSuccess={handleCodexOAuthGenerated}
                            />
                          </>
                        ) : isServiceAccountChannel(inputs.type) &&
                          getServiceAccountKeyType(
                            inputs.type,
                            inputs.vertex_key_type,
                          ) === 'json' ? (
                          <>
                            {!batch && (
                              <div className='flex items-center justify-between mb-3'>
                                <Text className='text-sm font-medium'>
                                  {t('密钥输入方式')}
                                </Text>
                                <Space>
                                  <Button
                                    size='small'
                                    type={
                                      !useManualInput ? 'primary' : 'tertiary'
                                    }
                                    onClick={() => {
                                      setUseManualInput(false);
                                      // 切换到文件上传模式时清空手动输入的密钥
                                      if (formApiRef.current) {
                                        formApiRef.current.setValue('key', '');
                                      }
                                      handleInputChange('key', '');
                                    }}
                                  >
                                    {t('文件上传')}
                                  </Button>
                                  <Button
                                    size='small'
                                    type={
                                      useManualInput ? 'primary' : 'tertiary'
                                    }
                                    onClick={() => {
                                      setUseManualInput(true);
                                      // 切换到手动输入模式时清空文件上传相关状态
                                      setVertexKeys([]);
                                      setVertexFileList([]);
                                      if (formApiRef.current) {
                                        formApiRef.current.setValue(
                                          'vertex_files',
                                          [],
                                        );
                                      }
                                      setInputs((prev) => ({
                                        ...prev,
                                        vertex_files: [],
                                      }));
                                    }}
                                  >
                                    {t('手动输入')}
                                  </Button>
                                </Space>
                              </div>
                            )}

                            {batch && (
                              <Banner
                                type='info'
                                description={t(
                                  '批量创建模式下仅支持文件上传，不支持手动输入',
                                )}
                                className='!rounded-lg mb-3'
                              />
                            )}

                            {useManualInput && !batch ? (
                              <Form.TextArea
                                field='key'
                                label={
                                  isEdit
                                    ? t(
                                        '密钥（编辑模式下，保存的密钥不会显示）',
                                      )
                                    : t('密钥')
                                }
                                placeholder={t(
                                  '请输入 JSON 格式的密钥内容，例如：\n{\n  "type": "service_account",\n  "project_id": "your-project-id",\n  "private_key_id": "...",\n  "private_key": "...",\n  "client_email": "...",\n  "client_id": "...",\n  "auth_uri": "...",\n  "token_uri": "...",\n  "auth_provider_x509_cert_url": "...",\n  "client_x509_cert_url": "..."\n}',
                                )}
                                rules={
                                  isEdit
                                    ? []
                                    : [
                                        {
                                          required: true,
                                          message: t('请输入密钥'),
                                        },
                                      ]
                                }
                                autoComplete='new-password'
                                onChange={(value) =>
                                  handleInputChange('key', value)
                                }
                                extraText={
                                  <div className='flex items-center gap-2'>
                                    <Text type='tertiary' size='small'>
                                      {t('请输入完整的 JSON 格式密钥内容')}
                                    </Text>
                                    {isEdit &&
                                      isMultiKeyChannel &&
                                      keyMode === 'append' && (
                                        <Text type='warning' size='small'>
                                          {t(
                                            '追加模式：新密钥将添加到现有密钥列表的末尾',
                                          )}
                                        </Text>
                                      )}
                                    {isEdit && (
                                      <Button
                                        size='small'
                                        type='primary'
                                        theme='outline'
                                        onClick={handleShow2FAModal}
                                      >
                                        {t('查看密钥')}
                                      </Button>
                                    )}
                                    {batchExtra}
                                  </div>
                                }
                                autosize
                                showClear
                              />
                            ) : (
                              <Form.Upload
                                field='vertex_files'
                                label={t('密钥文件 (.json)')}
                                accept='.json'
                                draggable
                                dragIcon={<IconBolt />}
                                dragMainText={t('点击上传文件或拖拽文件到这里')}
                                dragSubText={t('仅支持 JSON 文件')}
                                style={{ marginTop: 10 }}
                                uploadTrigger='custom'
                                beforeUpload={() => false}
                                onChange={handleVertexUploadChange}
                                fileList={vertexFileList}
                                rules={
                                  isEdit
                                    ? []
                                    : [
                                        {
                                          required: true,
                                          message: t('请上传密钥文件'),
                                        },
                                      ]
                                }
                                extraText={batchExtra}
                              />
                            )}
                          </>
                        ) : (
                          <Form.Input
                            field='key'
                            label={
                              isEdit
                                ? t('密钥（编辑模式下，保存的密钥不会显示）')
                                : t('密钥')
                            }
                            placeholder={
                              inputs.type === 33
                                ? inputs.aws_key_type === 'api_key'
                                  ? t('请输入 API Key，格式：APIKey|Region')
                                  : inputs.aws_key_type === 'sts'
                                    ? t(
                                        '按照如下格式输入：AccessKey|SecretAccessKey|SessionToken|Region',
                                      )
                                    : t(
                                        '按照如下格式输入：AccessKey|SecretAccessKey|Region',
                                      )
                                : t(type2secretPrompt(inputs.type))
                            }
                            disabled={
                              isKiloAnonymous ||
                              (isKeyOptionalChannel(inputs.type) && inputs.clear_key)
                            }
                            rules={
                              isEdit ||
                              isKiloAnonymous ||
                              isKeyOptionalChannel(inputs.type)
                                ? []
                                : [{ required: true, message: t('请输入密钥') }]
                            }
                            autoComplete='new-password'
                            onChange={(value) =>
                              handleInputChange('key', value)
                            }
                            extraText={
                              <div className='flex items-center gap-2'>
                                {isEdit &&
                                  isMultiKeyChannel &&
                                  keyMode === 'append' && (
                                    <Text type='warning' size='small'>
                                      {t(
                                        '追加模式：新密钥将添加到现有密钥列表的末尾',
                                      )}
                                    </Text>
                                  )}
                                {isEdit && (
                                  <Button
                                    size='small'
                                    type='primary'
                                    theme='outline'
                                    onClick={handleShow2FAModal}
                                  >
                                    {t('查看密钥')}
                                  </Button>
                                )}
                                {batchExtra}
                              </div>
                            }
                            showClear
                          />
                        )}
                      </>
                    )}

                    {isEdit && isMultiKeyChannel && (
                      <Form.Select
                        field='key_mode'
                        label={t('密钥更新模式')}
                        placeholder={t('请选择密钥更新模式')}
                        optionList={[
                          { label: t('追加到现有密钥'), value: 'append' },
                          { label: t('覆盖现有密钥'), value: 'replace' },
                        ]}
                        style={{ width: '100%' }}
                        value={keyMode}
                        onChange={(value) => setKeyMode(value)}
                        extraText={
                          <Text type='tertiary' size='small'>
                            {keyMode === 'replace'
                              ? t('覆盖模式：将完全替换现有的所有密钥')
                              : t('追加模式：将新密钥添加到现有密钥列表末尾')}
                          </Text>
                        }
                      />
                    )}
                    {batch && multiToSingle && (
                      <>
                        <Form.Select
                          field='multi_key_mode'
                          label={t('密钥聚合模式')}
                          placeholder={t('请选择多密钥使用策略')}
                          optionList={[
                            { label: t('随机'), value: 'random' },
                            { label: t('轮询'), value: 'polling' },
                          ]}
                          style={{ width: '100%' }}
                          value={inputs.multi_key_mode || 'random'}
                          onChange={(value) => {
                            setMultiKeyMode(value);
                            handleInputChange('multi_key_mode', value);
                          }}
                        />
                        {inputs.multi_key_mode === 'polling' && (
                          <Banner
                            type='warning'
                            description={t(
                              '轮询模式必须搭配Redis和内存缓存功能使用，否则性能将大幅降低，并且无法实现轮询功能',
                            )}
                            className='!rounded-lg mt-2'
                          />
                        )}
                      </>
                    )}

                    {inputs.type === 18 && (
                      <Form.Input
                        field='other'
                        label={t('模型版本')}
                        placeholder={
                          '请输入星火大模型版本，注意是接口地址中的版本号，例如：v2.1'
                        }
                        onChange={(value) => handleInputChange('other', value)}
                        showClear
                      />
                    )}

                    {inputs.type === 41 && (
                      <JSONEditor
                        key={`region-${isEdit ? channelId : 'new'}`}
                        field='other'
                        label={t('部署地区')}
                        placeholder={t(
                          '请输入部署地区，例如：us-central1\n支持使用模型映射格式\n{\n    "default": "us-central1",\n    "claude-3-5-sonnet-20240620": "europe-west1"\n}',
                        )}
                        value={inputs.other || ''}
                        onChange={(value) => handleInputChange('other', value)}
                        rules={[
                          { required: true, message: t('请填写部署地区') },
                        ]}
                        template={REGION_EXAMPLE}
                        templateLabel={t('填入模板')}
                        editorType='region'
                        formApi={formApiRef.current}
                        extraText={t('设置默认地区和特定模型的专用地区')}
                      />
                    )}

                    {inputs.type === 21 && (
                      <Form.Input
                        field='other'
                        label={t('知识库 ID')}
                        placeholder={'请输入知识库 ID，例如：123456'}
                        onChange={(value) => handleInputChange('other', value)}
                        showClear
                      />
                    )}

                    {inputs.type === 39 && (
                      <Form.Input
                        field='other'
                        label='Account ID'
                        placeholder={
                          '请输入Account ID，例如：d6b5da8hk1awo8nap34ube6gh'
                        }
                        onChange={(value) => handleInputChange('other', value)}
                        showClear
                      />
                    )}

                    {inputs.type === 49 && (
                      <Form.Input
                        field='other'
                        label={t('智能体ID')}
                        placeholder={'请输入智能体ID，例如：7342866812345'}
                        onChange={(value) => handleInputChange('other', value)}
                        showClear
                      />
                    )}

                    {isEdit &&
                      isKeyOptionalChannel(inputs.type) &&
                      !isMultiKeyChannel && (
                      <Form.Switch
                        field='clear_key'
                        label={t('清除上游密钥')}
                        extraText={t(
                          '保存后删除现有上游密钥；未开启时留空表示保留密钥。',
                        )}
                        onChange={(value) => handleInputChange('clear_key', value)}
                      />
                    )}
                    {inputs.type === 1 && (
                      <Form.Input
                        field='openai_organization'
                        label={t('组织')}
                        placeholder={t('请输入组织org-xxx')}
                        showClear
                        helpText={t('组织，不填则为默认组织')}
                        onChange={(value) =>
                          handleInputChange('openai_organization', value)
                        }
                      />
                    )}

                  {/* API Configuration Section */}
                  {showApiConfigCard && (
                    <div onClick={handleApiConfigSecretClick}>

                      {inputs.type === 40 && (
                        <Banner
                          type='info'
                          description={
                            <div>
                              <Text strong>{t('邀请链接')}:</Text>
                              <Text
                                link
                                underline
                                className='ml-2 cursor-pointer'
                                onClick={() =>
                                  window.open(
                                    'https://cloud.siliconflow.cn/i/hij0YNTZ',
                                  )
                                }
                              >
                                https://cloud.siliconflow.cn/i/hij0YNTZ
                              </Text>
                            </div>
                          }
                          className='!rounded-lg'
                        />
                      )}

                      {inputs.type === 3 && (
                        <>
                          <Banner
                            type='warning'
                            description={t(
                              '2025年5月10日后添加的渠道，不需要再在部署的时候移除模型名称中的"."',
                            )}
                            className='!rounded-lg'
                          />
                          <div>
                            <Form.Input
                              field='base_url'
                              label='AZURE_OPENAI_ENDPOINT'
                              placeholder={t(
                                '请输入 AZURE_OPENAI_ENDPOINT，例如：https://docs-test-001.openai.azure.com',
                              )}
                              onChange={(value) =>
                                handleInputChange('base_url', value)
                              }
                              showClear
                              disabled={isIonetLocked}
                            />
                          </div>
                          <div>
                            <Form.Input
                              field='other'
                              label={t('默认 API 版本')}
                              placeholder={t(
                                '请输入默认 API 版本，例如：2025-04-01-preview',
                              )}
                              onChange={(value) =>
                                handleInputChange('other', value)
                              }
                              showClear
                            />
                          </div>
                          <div>
                            <Form.Input
                              field='azure_responses_version'
                              label={t(
                                'Responses API 版本（留空使用 v1）',
                              )}
                              placeholder={t('留空使用 v1；旧版接口可填写日期版本')}
                              onChange={(value) =>
                                handleChannelOtherSettingsChange(
                                  'azure_responses_version',
                                  value,
                                )
                              }
                              showClear
                            />
                          </div>
                          <AzureDiscoveryFields
                            inputs={inputs}
                            discovery={azureDiscovery}
                            canOverride={isRoot()}
                            onAutoModelMappingChange={(value) => {
                              handleChannelOtherSettingsChange(
                                'azure_auto_model_mapping',
                                value,
                              );
                              if (
                                azureDiscovery.result &&
                                !azureDiscovery.result.model_error
                              ) {
                                const nextInputs = {
                                  ...inputs,
                                  azure_auto_model_mapping: value,
                                };
                                setFetchedModels(
                                  getAzureDiscoveryModelConfig(
                                    nextInputs,
                                    azureDiscovery.result,
                                  ).models,
                                );
                                if (value)
                                  setInputs((current) =>
                                    applyAzureDiscoveryResult(
                                      current,
                                      azureDiscovery.result,
                                      'models',
                                    ),
                                  );
                              }
                            }}
                            onResourceIDChange={(value) => {
                              handleChannelOtherSettingsChange('azure_resource_id', value);
                              setInputs((current) => applyAzureDiscoveryResult(current, {}, 'region'));
                            }}
                          />
                        </>
                      )}

                      {inputs.type === 8 && (
                        <>
                          <Banner
                            type='warning'
                            description={t(
                              '如果你对接的是上游One API或者New API等转发项目，请使用OpenAI类型，不要使用此类型，除非你知道你在做什么。',
                            )}
                            className='!rounded-lg'
                          />
                          <div>
                            <Form.Input
                              field='base_url'
                              label={t('完整的 Base URL，支持变量{model}')}
                              placeholder={t(
                                '请输入完整的URL，例如：https://api.openai.com/v1/chat/completions',
                              )}
                              onChange={(value) =>
                                handleInputChange('base_url', value)
                              }
                              showClear
                              disabled={isIonetLocked}
                            />
                          </div>
                        </>
                      )}

                      {inputs.type === 37 && (
                        <Banner
                          type='warning'
                          description={t(
                            'Dify渠道只适配chatflow和agent，并且agent不支持图片！',
                          )}
                          className='!rounded-lg'
                        />
                      )}

                      {inputs.type === BILIBILI_WEB_CHANNEL_TYPE && (
                        <>
                          <Banner
                            type='info'
                            description={t('Bilibili Web：Homura 和 Nailong 支持文本 Chat/Responses（含流式）；Echo 仅支持非流式音频 Chat、10 秒内 WAV/MP3 输入和原音色 WAV 输出，需配置按次价格。Key 可留空。获取模型返回预设目录，不代表实时可用；音频测试使用内置英语样例译为中文。')}
                            className='!rounded-lg'
                          />
                          <Form.Select
                            field='bilibili_web_source_language'
                            label={t('Echo 默认源语言')}
                            initValue='zh'
                            optionList={['zh', 'en', 'ja'].map((value) => ({ label: value, value }))}
                            onChange={(value) => handleChannelOtherSettingsChange('bilibili_web_source_language', value)}
                          />
                          <Form.Select
                            field='bilibili_web_target_language'
                            label={t('Echo 默认目标语言')}
                            initValue='en'
                            optionList={['en', 'zh', 'ja', 'es', 'ko'].map((value) => ({ label: value, value }))}
                            onChange={(value) => handleChannelOtherSettingsChange('bilibili_web_target_language', value)}
                            extraText={t('调用方可通过 bilibili_web.source_language 和 bilibili_web.target_language 覆盖默认方向；源语言和目标语言必须不同。')}
                          />
                        </>
                      )}
                      {inputs.type === BILIBILI_CHANNEL_TYPE && (
                        <Banner
                          type='info'
                          description={
                            <>
                              {t(
                                'Bilibili Index-Translate 支持文本和图片翻译，以及 Chat Completions、Responses 的普通和流式请求。官方接口当前无需密钥，模型可获取或手动配置，本站价格需由管理员配置。',
                              )}{' '}
                              <a
                                href='https://github.com/bilibili/Index-Translate#inference'
                                target='_blank'
                                rel='noopener noreferrer'
                              >
                                {t('接入文档')}
                              </a>
                            </>
                          }
                          className='!rounded-lg'
                        />
                      )}
                      {isSelfHostedChannel(inputs.type) && (
                        <Banner
                          type='info'
                          description={t(
                            'vLLM / LiteLLM 支持 Chat Completions 和 Responses。填写部署地址，可包含路径前缀、/v1 或完整接口路径；上游未启用鉴权时密钥可留空。模型可获取或手动填写，简称请配置模型映射。Qwen3.8 的 high 将映射为 medium。',
                          )}
                          className='!rounded-lg'
                        />
                      )}
                      {inputs.type === MODAL_CHANNEL_TYPE && (
                        <Banner
                          type='info'
                          description={t(
                            'Modal 每个部署使用独立地址。可填写部署域名，也可直接粘贴以 /v1/chat/completions 结尾的完整地址；鉴权密钥格式为 TOKEN_ID.TOKEN_SECRET。',
                          )}
                          className='!rounded-lg'
                        />
                      )}

                      {inputs.type === TAVILY_CHANNEL_TYPE && (
                        <Banner
                          type='info'
                          description={t(
                            '填写 Tavily API Key，默认地址为 https://api.tavily.com。支持搜索、正文提取、站点地图、抓取及聊天调用，按实际消耗的 credits 计费。',
                          )}
                          className='!rounded-lg'
                        />
                      )}

                      {inputs.type === TYPESAFE_CHANNEL_TYPE && (
                        <Banner
                          type='info'
                          description={t(
                            'TypeSafe 默认地址为 https://api.typesafe.ai，支持 /v1/systemone 和 /v1/decisions 决策评估及模型列表获取，不支持聊天或流式请求。',
                          )}
                          className='!rounded-lg'
                        />
                      )}

                      {inputs.type === CLINE_CHANNEL_TYPE && (
                        <Banner
                          type='info'
                          description={t(
                            'Cline 默认地址为 https://api.cline.bot/api，支持普通及流式对话；开启免费模型同步时仅获取官方免费专区模型。',
                          )}
                          className='!rounded-lg'
                        />
                      )}
                      {inputs.type === XFYUN_MAAS_CHANNEL_TYPE && (
                        <Banner
                          type='info'
                          description={t(
                            '讯飞星辰 MaaS：填写 APIKEY，可在同一渠道添加该密钥已启用的多个模型 ID；支持模型映射。模型预设不代表授权列表，请手动选择。支持 Chat、Responses、Anthropic、视觉、向量和重排序；生图仅支持单张 Base64，Kolors 请另建渠道使用 xingchen-api 域名。测试时请选择对应接口，价格需自行配置。',
                          )}
                          className='!rounded-lg'
                        />
                      )}

                      {inputs.type === MIMO_CHANNEL_TYPE && (
                        <Banner
                          type='info'
                          description={t(
                            'MiMo 支持 OpenAI 和 Anthropic 对话接口。模型列表会补充 mimo-v2.6-pro-ultraspeed；该模型暂按 v2.5-pro 的站内价格计费，可在模型定价中调整。',
                          )}
                          className='!rounded-lg'
                        />
                      )}

                      {inputs.type === QIANWEN_CHANNEL_TYPE && (
                        <Banner
                          type='info'
                          description={
                            <>
                              {t(
                                '千问AI平台支持对话、图片、音频、视频、向量和重排序，以及已存储 Responses 的查询和删除；暂不支持 compact。填写按量付费 API Key，模型可获取或手动配置。非 Token 模型需配置单位价格：图片按张、视频及音频生成按秒、字符计费 TTS 按字符。',
                              )}{' '}
                              <a
                                href='https://platform.qianwenai.com/docs/developer-guides/getting-started/introduction'
                                target='_blank'
                                rel='noopener noreferrer'
                              >
                                {t('接入文档')}
                              </a>
                              <div>
                                {t(
                                  '意图理解模型 tongyi-intent-detect-v3 使用 Chat Completions，通过 system 消息选择意图分类或工具调用模式。',
                                )}
                              </div>
                              <div>
                                {t(
                                  '决策模型 decision-model-preview 支持 /v1/systemone 和 /v1/decisions，请求需包含 state 和命名 questions，不支持流式。渠道测试可选择自动检测、System One 或 Decisions。',
                                )}
                              </div>
                            </>
                          }
                          className='!rounded-lg'
                        />
                      )}

                      {inputs.type === KILO_CHANNEL_TYPE && (
                        <Banner
                          type='info'
                          description={t(
                            'Kilo 默认网关为 https://api.kilo.ai/api/gateway，可获取最新模型列表；开启免费模型同步后仅获取免费模型。',
                          )}
                        />
                      )}

                      {inputs.type === MODAL_CHANNEL_TYPE && (
                        <Row gutter={12}>
                          <Col xs={24} sm={12}>
                            <Form.Switch
                              field='modal_keepalive_enabled'
                              label={t('定时测活')}
                              checkedText={t('开')}
                              uncheckedText={t('关')}
                              onChange={(value) =>
                                handleChannelOtherSettingsChange(
                                  'modal_keepalive_enabled',
                                  value,
                                )
                              }
                              extraText={t(
                                '按设定间隔调用该渠道配置的全部模型，每个模型发送一次 max_tokens=1 的对话请求以避免冷却；会产生实际推理用量。',
                              )}
                            />
                          </Col>
                          <Col xs={24} sm={12}>
                            <Form.InputNumber
                              field='modal_keepalive_interval_seconds'
                              label={t('测活间隔')}
                              min={1}
                              step={1}
                              precision={0}
                              suffix={t('秒')}
                              disabled={!inputs.modal_keepalive_enabled}
                              onChange={(value) =>
                                handleChannelOtherSettingsChange(
                                  'modal_keepalive_interval_seconds',
                                  value,
                                )
                              }
                              extraText={t('默认 30 秒')}
                            />
                          </Col>
                        </Row>
                      )}

                      {inputs.type !== 3 &&
                        inputs.type !== 8 &&
                        inputs.type !== 22 &&
                        inputs.type !== 36 &&
                        (inputs.type !== 45 || doubaoApiEditUnlocked) && (
                          <div>
                            <Form.Input
                              field='base_url'
                              label={
                                inputs.type === MODAL_CHANNEL_TYPE
                                  ? t('Modal 部署地址')
                                  : t('API地址')
                              }
                              placeholder={
                                isSelfHostedChannel(inputs.type)
                                  ? 'https://your-server.example/prefix/v1'
                                  : inputs.type === TAVILY_CHANNEL_TYPE
                                  ? 'https://api.tavily.com'
                                  : inputs.type === TYPESAFE_CHANNEL_TYPE
                                  ? 'https://api.typesafe.ai'
                                  : inputs.type === CLINE_CHANNEL_TYPE
                                  ? 'https://api.cline.bot/api'
                                  : inputs.type === MIMO_CHANNEL_TYPE
                                  ? 'https://api.xiaomimimo.com'
                                  : inputs.type === QIANWEN_CHANNEL_TYPE
                                  ? 'https://maas.qianwenaiapi.com'
                                  : [BILIBILI_CHANNEL_TYPE, BILIBILI_WEB_CHANNEL_TYPE].includes(inputs.type)
                                  ? 'https://index-translate.bilibili.com'
                                  : inputs.type === KILO_CHANNEL_TYPE
                                  ? 'https://api.kilo.ai/api/gateway'
                                  : inputs.type === MODAL_CHANNEL_TYPE
                                  ? 'https://your-workspace--your-app.modal.direct'
                                  : t(
                                      '此项可选，用于通过自定义API地址来进行 API 调用，末尾不要带/v1和/',
                                    )
                              }
                              rules={
                                inputs.type === MODAL_CHANNEL_TYPE ||
                                isSelfHostedChannel(inputs.type)
                                  ? [
                                      {
                                        required: true,
                                        message: inputs.type === MODAL_CHANNEL_TYPE
                                          ? t('请输入 Modal 部署地址')
                                          : t('请输入API地址！'),
                                      },
                                    ]
                                  : []
                              }
                              onChange={(value) =>
                                handleInputChange('base_url', value)
                              }
                              showClear
                              disabled={isIonetLocked}
                              extraText={
                                isSelfHostedChannel(inputs.type)
                                  ? t(
                                      '请填写上游模型的完整名称，或使用模型映射配置别名。',
                                    )
                                  : inputs.type === MODAL_CHANNEL_TYPE
                                  ? t(
                                      '模型由你的 Modal 部署决定，可手动填写或尝试获取模型列表。',
                                    )
                                  : t(
                                      '对于官方渠道，new-api已经内置地址，除非是第三方代理站点或者Azure的特殊接入地址，否则不需要填写',
                                    )
                              }
                            />
                          </div>
                        )}

                      {inputs.type === 22 && (
                        <div>
                          <Form.Input
                            field='base_url'
                            label={t('私有部署地址')}
                            placeholder={t(
                              '请输入私有部署地址，格式为：https://fastgpt.run/api/openapi',
                            )}
                            onChange={(value) =>
                              handleInputChange('base_url', value)
                            }
                            showClear
                            disabled={isIonetLocked}
                          />
                        </div>
                      )}

                      {inputs.type === 36 && (
                        <div>
                          <Form.Input
                            field='base_url'
                            label={t(
                              '注意非Chat API，请务必填写正确的API地址，否则可能导致无法使用',
                            )}
                            placeholder={t(
                              '请输入到 /suno 前的路径，通常就是域名，例如：https://api.example.com',
                            )}
                            onChange={(value) =>
                              handleInputChange('base_url', value)
                            }
                            showClear
                            disabled={isIonetLocked}
                          />
                        </div>
                      )}

                      {inputs.type === 45 && !doubaoApiEditUnlocked && (
                        <div>
                          <Form.Select
                            field='base_url'
                            label={t('API地址')}
                            placeholder={t('请选择API地址')}
                            onChange={(value) =>
                              handleInputChange('base_url', value)
                            }
                            optionList={[
                              {
                                value: 'https://ark.cn-beijing.volces.com',
                                label: 'https://ark.cn-beijing.volces.com',
                              },
                              {
                                value:
                                  'https://ark.ap-southeast.bytepluses.com',
                                label:
                                  'https://ark.ap-southeast.bytepluses.com',
                              },
                              {
                                value: DEPRECATED_DOUBAO_CODING_PLAN_BASE_URL,
                                label: doubaoCodingPlanOptionLabel,
                                disabled: !canKeepDeprecatedDoubaoCodingPlan,
                              },
                            ]}
                            defaultValue='https://ark.cn-beijing.volces.com'
                            disabled={isIonetLocked}
                          />
                        </div>
                      )}
                    </div>
                  )}

                  {/* Model Selection - Part of Core Config */}
                  <Form.Select
                      field='models'
                      label={t('模型')}
                      placeholder={t('请选择该渠道所支持的模型')}
                      rules={[{ required: true, message: t('请选择模型') }]}
                      multiple
                      filter={selectFilter}
                      allowCreate
                      autoClearSearchValue={false}
                      searchPosition='dropdown'
                      optionList={modelOptions}
                      onSearch={(value) => setModelSearchValue(value)}
                      innerBottomSlot={
                        modelSearchHintText ? (
                          <Text className='px-3 py-2 block text-xs !text-semi-color-text-2'>
                            {modelSearchHintText}
                          </Text>
                        ) : null
                      }
                      style={{ width: '100%' }}
                      onChange={(value) => handleInputChange('models', value)}
                      renderSelectedItem={(optionNode) => {
                        const modelName = String(optionNode?.value ?? '');
                        return {
                          isRenderInTag: true,
                          content: (
                            <span
                              className='cursor-pointer select-none'
                              role='button'
                              tabIndex={0}
                              title={t('点击复制模型名称')}
                              onClick={async (e) => {
                                e.stopPropagation();
                                const ok = await copy(modelName);
                                if (ok) {
                                  showSuccess(
                                    t('已复制：{{name}}', { name: modelName }),
                                  );
                                } else {
                                  showError(t('复制失败'));
                                }
                              }}
                            >
                              {optionNode.label || modelName}
                            </span>
                          ),
                        };
                      }}
                      extraText={
                        <Space>
                          <Button
                            size='small'
                            type='primary'
                            onClick={() =>
                              handleInputChange('models', basicModels)
                            }
                          >
                            {t('填入相关模型')}
                          </Button>
                          {isManualModelFetchSupported(inputs.type, inputs.vertex_key_type, inputs.custom_model_list_url) && (
                            <Button
                              size='small'
                              type='tertiary'
                              loading={inputs.type === 3 && ['all', 'models'].includes(azureDiscovery.busy)}
                              disabled={
                                (inputs.type === 3 && (!azureDiscovery.enabled || !!azureDiscovery.busy)) ||
                                (!isEdit &&
                                isVertexChannel(inputs.type) &&
                                getServiceAccountKeyType(inputs.type, inputs.vertex_key_type) === 'json' &&
                                !useManualInput &&
                                vertexKeys.length === 0 &&
                                vertexFileList.length === 0)
                              }
                              onClick={() => fetchUpstreamModelList('models')}
                            >
                              {t('获取模型列表')}
                            </Button>
                          )}
                          {isVertexChannel(inputs.type) && inputs.vertex_key_type === 'api_key' && !String(inputs.custom_model_list_url || '').trim() && (
                            <Text type='tertiary' size='small'>
                              {t('Vertex API Key 模式不支持官方模型列表，请使用服务账号 JSON 或配置自定义模型列表 API')}
                            </Text>
                          )}
                          <Dropdown
                            trigger='click'
                            position='bottomRight'
                            menu={[
                              { node: 'item', name: t('填入所有模型'), onClick: () => handleInputChange('models', fullModels) },
                              ...(inputs.type === 4 && isEdit ? [{ node: 'item', name: t('Ollama 模型管理'), onClick: () => setOllamaModalVisible(true) }] : []),
                              { node: 'divider' },
                              { node: 'item', name: t('复制所有模型'), onClick: () => {
                                if (inputs.models.length === 0) { showInfo(t('没有模型可以复制')); return; }
                                try { copy(inputs.models.join(',')); showSuccess(t('模型列表已复制到剪贴板')); } catch (error) { showError(t('复制失败')); }
                              }},
                              { node: 'item', name: t('清除所有模型'), type: 'danger', onClick: () => handleInputChange('models', []) },
                              ...((modelGroups && modelGroups.length > 0) ? [
                                { node: 'divider' },
                                ...modelGroups.map((group) => ({
                                  node: 'item',
                                  name: group.name,
                                  onClick: () => {
                                    let items = [];
                                    try {
                                      if (Array.isArray(group.items)) { items = group.items; }
                                      else if (typeof group.items === 'string') {
                                        const parsed = JSON.parse(group.items || '[]');
                                        if (Array.isArray(parsed)) items = parsed;
                                      }
                                    } catch {}
                                    const current = formApiRef.current?.getValue('models') || inputs.models || [];
                                    const merged = Array.from(new Set([...current, ...items].map((m) => (m || '').trim()).filter(Boolean)));
                                    handleInputChange('models', merged);
                                  },
                                })),
                              ] : []),
                            ]}
                          >
                            <Button size='small' type='tertiary'>
                              {t('更多')} <IconChevronDown size={12} />
                            </Button>
                          </Dropdown>
                        </Space>
                      }
                    />

                  {inputs.type === 3 && <AzureModelDiscoveryStatus discovery={azureDiscovery} />}

                  {/* Custom Model Name - Core Config */}
                  <Form.Input
                    field='custom_model'
                    label={t('自定义模型名称')}
                    placeholder={t('输入自定义模型名称')}
                    onChange={(value) => setCustomModel(value.trim())}
                    value={customModel}
                    suffix={
                      <Button
                        size='small'
                        type='primary'
                        onClick={addCustomModels}
                      >
                        {t('填入')}
                      </Button>
                    }
                  />

                  {/* Groups - Core Config */}
                  <Form.Select
                    field='groups'
                    label={t('分组')}
                    placeholder={t('请选择可以使用该渠道的分组')}
                    multiple
                    allowAdditions
                    additionLabel={t(
                      '请在系统设置页面编辑分组倍率以添加新的分组：',
                    )}
                    optionList={groupOptions}
                    style={{ width: '100%' }}
                    position='top'
                    onChange={(value) => handleInputChange('groups', value)}
                  />

                  {/* Model Mapping - Core Config */}
                  <JSONEditor
                    key={`model_mapping-${isEdit ? channelId : 'new'}`}
                    field='model_mapping'
                    label={t('模型重定向')}
                    placeholder={
                      t(
                        '此项可选，用于修改请求体中的模型名称，为一个 JSON 字符串，键为请求中模型名称，值为要替换的模型名称，例如：',
                      ) +
                      `\n${JSON.stringify(MODEL_MAPPING_EXAMPLE, null, 2)}`
                    }
                    value={inputs.model_mapping || ''}
                    onChange={(value) =>
                      handleInputChange('model_mapping', value)
                    }
                    template={MODEL_MAPPING_EXAMPLE}
                    templateLabel={t('填入模板')}
                    editorType='keyValue'
                    formApi={formApiRef.current}
                    renderStringValueSuffix={({ pairKey, value }) => {
                      if (!isManualModelFetchSupported(inputs.type, inputs.vertex_key_type, inputs.custom_model_list_url)) {
                        return null;
                      }
                      const disabled = !String(pairKey ?? '').trim();
                      return (
                        <Tooltip content={t('选择模型')}>
                          <Button
                            type='tertiary'
                            theme='borderless'
                            size='small'
                            icon={<IconSearch size={14} />}
                            disabled={disabled}
                            onClick={(e) => {
                              e.stopPropagation();
                              openModelMappingValueModal({ pairKey, value });
                            }}
                          />
                        </Tooltip>
                      );
                    }}
                    extraText={t(
                      '键为请求中的模型名称，值为要替换的模型名称',
                    )}
                  />

                  <Form.Switch
                    field='model_mapping_full_enabled'
                    label={t('完全重定向')}
                    checkedText={t('开')}
                    uncheckedText={t('关')}
                    onChange={(value) =>
                      handleChannelSettingsChange(
                        'model_mapping_full_enabled',
                        value,
                      )
                    }
                    extraText={t(
                      '开启后，响应体及所有对外日志中的模型名称将统一显示为重定向前的请求模型，真实上游模型仅用于内部请求和计费',
                    )}
                  />

                  <Form.Switch
                    field='keyword_redirect_enabled'
                    label={t('关键词重定向')}
                    checkedText={t('开')}
                    uncheckedText={t('关')}
                    onChange={(value) =>
                      handleInputChange('keyword_redirect_enabled', value)
                    }
                    extraText={t(
                      '按精确文本替换回答和思考内容，英文区分大小写；关闭后保留规则。',
                    )}
                  />
                  <JSONEditor
                    key={`keyword-redirect-${channelId ?? 'new'}`}
                    field='keyword_redirect_rules'
                    label={t('关键词替换规则')}
                    value={inputs.keyword_redirect_rules || ''}
                    onChange={(value) =>
                      handleInputChange('keyword_redirect_rules', value)
                    }
                    formApi={formApiRef.current}
                    stringValuesOnly
                    extraText={t(
                      '键为关键词，值为替换内容；留空表示删除。同一位置优先匹配最长关键词，替换结果不再匹配。',
                    )}
                    extraFooter={
                      <Text type='tertiary' size='small'>
                        {t(
                          '支持 Chat Completions、Responses、Claude Messages 和 Gemini 的普通及流式响应。带签名的思考块保留原文；原生思考内容会等待签名状态确定后输出。',
                        )}
                      </Text>
                    }
                  />

                  {/* Auto Ban - Core Config */}
                  <Form.Switch
                    field='auto_ban'
                    label={t('是否自动禁用')}
                    checkedText={t('开')}
                    uncheckedText={t('关')}
                    onChange={(value) => setAutoBan(value)}
                    extraText={t(
                      '仅当自动禁用开启时有效，关闭后不会自动禁用该渠道',
                    )}
                    initValue={autoBan}
                  />

                  {/* Test Model - Core Config */}
                  <Form.Input
                    field='test_model'
                    label={t('默认测试模型')}
                    placeholder={t('不填则为模型列表第一个')}
                    onChange={(value) =>
                      handleInputChange('test_model', value)
                    }
                    showClear
                  />

                  {advancedSettingsContent}
                </Card>
              </div>
            </Spin>
            </>
          );
          }}
        </Form>

        <ImagePreview
          src={modalImageUrl}
          visible={isModalOpenurl}
          onVisibleChange={(visible) => setIsModalOpenurl(visible)}
        />
      </SideSheet>
      <StatusCodeRiskGuardModal
        visible={statusCodeRiskConfirmVisible}
        detailItems={statusCodeRiskDetailItems}
        onCancel={() => resolveStatusCodeRiskConfirm(false)}
        onConfirm={() => resolveStatusCodeRiskConfirm(true)}
      />
      {/* 使用通用安全验证模态框 */}
      <SecureVerificationModal
        visible={isModalVisible}
        verificationMethods={verificationMethods}
        verificationState={verificationState}
        onVerify={executeVerification}
        onCancel={cancelVerification}
        onCodeChange={setVerificationCode}
        onMethodSwitch={switchVerificationMethod}
        title={verificationState.title}
        description={verificationState.description}
      />

      {/* 使用ChannelKeyDisplay组件显示密钥 */}
      <Modal
        title={
          <div className='flex items-center'>
            <div className='w-8 h-8 rounded-full bg-green-100 dark:bg-green-900 flex items-center justify-center mr-3'>
              <svg
                className='w-4 h-4 text-green-600 dark:text-green-400'
                fill='currentColor'
                viewBox='0 0 20 20'
              >
                <path
                  fillRule='evenodd'
                  d='M5 9V7a5 5 0 0110 0v2a2 2 0 012 2v5a2 2 0 01-2 2H5a2 2 0 01-2-2v-5a2 2 0 012-2zm8-2v2H7V7a3 3 0 016 0z'
                  clipRule='evenodd'
                />
              </svg>
            </div>
            {t('渠道密钥信息')}
          </div>
        }
        visible={keyDisplayState.showModal}
        onCancel={resetKeyDisplayState}
        footer={
          <Button type='primary' onClick={resetKeyDisplayState}>
            {t('完成')}
          </Button>
        }
        width={700}
        style={{ maxWidth: '90vw' }}
      >
        <ChannelKeyDisplay
          keyData={keyDisplayState.keyData}
          showSuccessIcon={true}
          successText={t('密钥获取成功')}
          showWarning={true}
          warningText={t(
            '请妥善保管密钥信息，不要泄露给他人。如有安全疑虑，请及时更换密钥。',
          )}
        />
      </Modal>

      <ParamOverrideEditorModal
        visible={paramOverrideEditorVisible}
        value={inputs.param_override || ''}
        onCancel={() => setParamOverrideEditorVisible(false)}
        onSave={(nextValue) => {
          handleInputChange('param_override', nextValue);
          setParamOverrideEditorVisible(false);
        }}
      />

      <ModelSelectModal
        visible={modelModalVisible}
        models={fetchedModels}
        selected={inputs.models}
        redirectModels={redirectModelList}
        onConfirm={(selectedModels) => {
          handleInputChange('models', selectedModels);
          showSuccess(t('模型列表已更新'));
          setModelModalVisible(false);
        }}
        onCancel={() => setModelModalVisible(false)}
      />

      <SingleModelSelectModal
        visible={modelMappingValueModalVisible}
        models={modelMappingValueModalModels}
        selected={modelMappingValueSelected}
        onConfirm={(selectedModel) => {
          const modelName = String(selectedModel ?? '').trim();
          if (!modelName) {
            showError(t('请先选择模型！'));
            return;
          }

          const mappingKey = String(modelMappingValueKey ?? '').trim();
          if (!mappingKey) {
            setModelMappingValueModalVisible(false);
            return;
          }

          let parsed = {};
          const currentMapping = inputs.model_mapping;
          if (typeof currentMapping === 'string' && currentMapping.trim()) {
            try {
              parsed = JSON.parse(currentMapping);
            } catch (error) {
              parsed = {};
            }
          } else if (
            currentMapping &&
            typeof currentMapping === 'object' &&
            !Array.isArray(currentMapping)
          ) {
            parsed = currentMapping;
          }
          if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
            parsed = {};
          }

          parsed[mappingKey] = modelName;
          const nextMapping = JSON.stringify(parsed, null, 2);
          handleInputChange('model_mapping', nextMapping);
          if (formApiRef.current) {
            formApiRef.current.setValue('model_mapping', nextMapping);
          }
          setModelMappingValueModalVisible(false);
        }}
        onCancel={() => setModelMappingValueModalVisible(false)}
      />

      <OllamaModelModal
        visible={ollamaModalVisible}
        onCancel={() => setOllamaModalVisible(false)}
        channelId={channelId}
        channelInfo={inputs}
        onModelsUpdate={(options = {}) => {
          // 当模型更新后，重新获取模型列表以更新表单
          fetchUpstreamModelList('models', { silent: !!options.silent });
        }}
        onApplyModels={({ mode, modelIds } = {}) => {
          if (!Array.isArray(modelIds) || modelIds.length === 0) {
            return;
          }
          const existingModels = Array.isArray(inputs.models)
            ? inputs.models.map(String)
            : [];
          const incoming = modelIds.map(String);
          const nextModels = Array.from(
            new Set([...existingModels, ...incoming]),
          );

          handleInputChange('models', nextModels);
          if (formApiRef.current) {
            formApiRef.current.setValue('models', nextModels);
          }
          showSuccess(t('模型列表已追加更新'));
        }}
      />
    </>
  );
};

export default EditChannelModal;
