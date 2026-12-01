<script setup lang="ts">
import { computed } from "vue";
import { FormShell } from "@/components/acrux-ui/actions";
import { Select } from "@/components/acrux-ui/fields";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field";
import { InputGroup, InputGroupInput } from "@/components/ui/input-group";
import { useDnsCredentialStore } from "@/stores/dnsCredentials";
import { useDomainStore } from "@/stores/domains";
import type { dnsCredential } from "@server/core/dns-credentials";

const props = defineProps<{ id: string | undefined }>();
const emit = defineEmits<{ (e: "close"): void }>();

const id = computed(() => props.id);
const { useUpsert } = useDomainStore();
const [form, issues, status, submit] = useUpsert(id);

const { useAll: useAllCredentials } = useDnsCredentialStore();
const [credentials, credentialsStatus] = useAllCredentials();

const transformCredential = (c: dnsCredential.DnsCredential) => ({
  value: c.id,
  label: c.name || c.id.slice(0, 8),
});
</script>

<template>
  <FormShell
    :title="`${id ? '编辑' : '新建'}域名`"
    :status="status"
    :validate="issues.validate"
    :submit="submit"
    class="w-full max-w-2xl"
    @close="emit('close')"
  >
    <Field :data-invalid="issues.errors('name').length > 0">
      <FieldLabel for="name">域名</FieldLabel>
      <InputGroup>
        <InputGroupInput
          id="name"
          v-model="form.name"
          autocomplete="off"
          placeholder="如 example.com 或 sub.example.com"
          class="font-mono"
          @focus="issues.ingore('name')"
        />
      </InputGroup>
      <FieldDescription> 支持根域和子域，禁止通配符 *. </FieldDescription>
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
      <FieldLabel>DNS 凭据</FieldLabel>
      <Select
        v-model="form.dnsCredentialId"
        :items="credentials"
        :status="credentialsStatus"
        :transform-fn="transformCredential"
        placeholder="未绑定凭据"
        clearable
      />
      <FieldDescription> 未绑定凭据的域名暂不可用于证书签发 </FieldDescription>
    </Field>
  </FormShell>
</template>
