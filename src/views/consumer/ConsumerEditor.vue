<script setup lang="ts">
import { computed } from "vue";
import { FormShell } from "@/components/acrux-ui/actions";
import { Select } from "@/components/acrux-ui/fields";
import { Button } from "@/components/ui/button";
import { Field, FieldError, FieldLabel } from "@/components/ui/field";
import { InputGroup, InputGroupInput } from "@/components/ui/input-group";
import { useAcmeAccountStore } from "@/stores/acmeAccounts";
import { useConsumerStore } from "@/stores/consumers";
import { Plus, Trash2 } from "@lucide/vue";
import type { acmeAccount } from "@server/core/acme-accounts";

const props = defineProps<{ id: string | undefined }>();
const emit = defineEmits<{ (e: "close"): void }>();

const id = computed(() => props.id);
const { useUpsert } = useConsumerStore();
const [form, issues, status, submit] = useUpsert(id);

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
    :validate="issues.validate"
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
  </FormShell>
</template>
