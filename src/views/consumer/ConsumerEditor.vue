<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { FormShell } from "@/components/acrux-ui/actions";
import { Select } from "@/components/acrux-ui/fields";
import { Button } from "@/components/ui/button";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field";
import { InputGroup, InputGroupInput } from "@/components/ui/input-group";
import { Textarea } from "@/components/ui/textarea";
import { useAcmeAccountStore } from "@/stores/acmeAccounts";
import { useConsumerStore } from "@/stores/consumers";
import { Plus, Trash2 } from "@lucide/vue";
import type { acmeAccount } from "@server/core/acme-accounts";

const props = defineProps<{ id: string | undefined }>();
const emit = defineEmits<{ (e: "close"): void }>();

const id = computed(() => props.id);
const { useUpsert } = useConsumerStore();
const [form, issues, status, submit] = useUpsert(id);

// 来源 CIDR 以多行文本编辑；提交时再同步回表单，避免逐键校验打断输入。
const cidrsText = ref("");
watch(
  () => form.allowCidrs.join("\n"),
  (text) => {
    cidrsText.value = text;
  },
  { immediate: true },
);

const validate = async () => {
  form.allowCidrs = cidrsText.value
    .split(/[\n,]+/)
    .map((value) => value.trim())
    .filter(Boolean);
  return issues.validate();
};

// ACME 账户候选池。
const { useAll: useAllAccounts } = useAcmeAccountStore();
const [accounts, accountsStatus] = useAllAccounts();

const transformAccount = (a: acmeAccount.AcmeAccount) => ({
  value: a.id,
  label: a.name || a.id.slice(0, 8),
});

const ruleTypes = [
  { value: "fulltext", label: "全文" },
  { value: "suffix", label: "后缀" },
];

const addRule = () => form.allow.push({ type: "suffix", pattern: "" });
const removeRule = (i: number) => form.allow.splice(i, 1);
</script>

<template>
  <FormShell
    :title="`${id ? '编辑' : '新建'}消费者`"
    :status="status"
    :validate="validate"
    :submit="submit"
    class="w-full max-w-2xl"
    @close="emit('close')"
  >
    <Field :data-invalid="issues.errors('name').length > 0">
      <FieldLabel for="name">名称</FieldLabel>
      <InputGroup>
        <InputGroupInput
          id="name"
          v-model="form.name"
          autocomplete="off"
          placeholder="如 部署机器人"
          @focus="issues.ingore('name')"
        />
      </InputGroup>
      <FieldError :errors="issues.errors('name')" />
    </Field>
    <Field>
      <FieldLabel for="description">描述</FieldLabel>
      <InputGroup>
        <InputGroupInput
          id="description"
          v-model="form.description"
          autocomplete="off"
          placeholder="可选"
        />
      </InputGroup>
    </Field>
    <Field>
      <FieldLabel>ACME 账户</FieldLabel>
      <Select
        v-model="form.acmeAccountId"
        :items="accounts"
        :status="accountsStatus"
        :transform-fn="transformAccount"
        placeholder="未绑定账户"
        clearable
      />
    </Field>
    <Field :data-invalid="issues.errors('allow').length > 0">
      <FieldLabel>允许的域名规则</FieldLabel>
      <div class="flex flex-col gap-2">
        <div
          v-for="(rule, i) in form.allow"
          :key="i"
          class="flex items-center gap-2"
        >
          <Select
            v-model="rule.type"
            :items="ruleTypes"
            class="w-24 shrink-0"
          />
          <InputGroup class="flex-1">
            <InputGroupInput
              v-model="rule.pattern"
              autocomplete="off"
              :placeholder="
                rule.type === 'suffix' ? '.example.com' : 'app.example.com'
              "
              @focus="issues.ingore('allow')"
            />
          </InputGroup>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            class="text-destructive hover:text-destructive"
            @click="removeRule(i)"
          >
            <Trash2 />
          </Button>
        </div>
        <Button
          type="button"
          variant="secondary"
          size="sm"
          class="self-start"
          @click="addRule"
        >
          <Plus />添加规则
        </Button>
      </div>
      <FieldError :errors="issues.errors('allow')" />
    </Field>
    <Field :data-invalid="issues.errors('allowCidrs').length > 0">
      <FieldLabel for="allowCidrs">来源 CIDR</FieldLabel>
      <Textarea
        id="allowCidrs"
        v-model="cidrsText"
        aria-describedby="allow-cidrs-help"
        :aria-invalid="issues.errors('allowCidrs').length > 0"
        autocomplete="off"
        autocapitalize="none"
        spellcheck="false"
        class="font-mono text-xs"
        rows="3"
        placeholder="10.0.0.0/8
2001:db8::/32"
        @focus="issues.ingore('allowCidrs')"
      />
      <FieldDescription id="allow-cidrs-help">
        每行一条，支持 IPv4/IPv6 网段或单个地址；留空表示不限制来源。 只按
        Cloudflare 提供的客户端 IP
        匹配，配置后所有消费者请求（含管理端）都受限制。
      </FieldDescription>
      <FieldError :errors="issues.errors('allowCidrs')" />
    </Field>
  </FormShell>
</template>
