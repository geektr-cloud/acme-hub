<script setup lang="ts">
import {
  computed,
  ref,
  useAttrs,
  useId,
  watch,
  type HTMLAttributes,
} from "vue";
import { Textarea } from "@/components/ui/textarea";
import { cn } from "cn";
import FieldError from "./FieldError.vue";
import { useFieldAccessibility } from "./fieldAccessibility";

defineOptions({ name: "JsonTextArea", inheritAttrs: false });

const props = withDefaults(
  defineProps<{
    disabled?: boolean;
    class?: HTMLAttributes["class"];
    id?: string;
    invalidText?: string;
  }>(),
  {
    disabled: false,
    class: undefined,
    id: undefined,
    invalidText: "JSON 格式无效",
  },
);

const model = defineModel<unknown>();
const emit = defineEmits<{ "update:invalid": [invalid: boolean] }>();

// The textarea is the control root: native attrs (aria-*, data-*, listeners) land there, class merges on the wrapper.
// Error descriptions use the same conditional id contract as the composite fields.
const attrs = useAttrs();
const generatedId = useId();
const fieldId = computed(() => props.id ?? `${generatedId}-json`);
const invalid = ref(false);
const { errorId, describedBy } = useFieldAccessibility(
  () => invalid.value,
  () => `${fieldId.value}-error`,
);

type AriaInvalid = boolean | "true" | "false" | "grammar" | "spelling";

const externalInvalid = computed<AriaInvalid | undefined>(() => {
  const value = attrs["aria-invalid"];
  if (
    value === true ||
    value === false ||
    value === "true" ||
    value === "false" ||
    value === "grammar" ||
    value === "spelling"
  ) {
    return value;
  }
  return undefined;
});

const invalidState = computed<AriaInvalid | undefined>(() =>
  invalid.value ? true : externalInvalid.value,
);

const stringify = (value: unknown) =>
  JSON.stringify(value ?? null, null, 2) ?? "null";
const text = ref(stringify(model.value));

watch(model, (value) => {
  // Skip if our current text already represents this value (user is mid-edit).
  try {
    if (JSON.stringify(JSON.parse(text.value)) === JSON.stringify(value))
      return;
  } catch {
    // Text is currently invalid — always sync.
  }
  text.value = stringify(value);
  invalid.value = false;
  emit("update:invalid", false);
});

const onInput = (event: Event) => {
  const raw = (event.target as HTMLTextAreaElement).value;
  text.value = raw;
  try {
    model.value = JSON.parse(raw) as unknown;
    invalid.value = false;
    emit("update:invalid", false);
  } catch {
    // Keep the last valid value upstream; only flag the draft as unparseable.
    invalid.value = true;
    emit("update:invalid", true);
  }
};
</script>

<template>
  <div
    data-slot="json-textarea"
    :class="cn('flex min-w-0 flex-col gap-1', props.class)"
  >
    <Textarea
      :id="fieldId"
      v-bind="attrs"
      :value="text"
      :disabled="disabled"
      :aria-invalid="invalidState"
      :aria-describedby="describedBy"
      class="font-mono text-xs"
      spellcheck="false"
      @input="onInput"
    />
    <FieldError v-if="invalid" :id="errorId" data-slot="json-textarea-error">
      <slot name="error">{{ invalidText }}</slot>
    </FieldError>
  </div>
</template>
