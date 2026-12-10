<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from "vue";
import { Notice } from "../display";

const props = withDefaults(
  defineProps<{
    id: string;
    message?: string | null;
  }>(),
  {
    message: "",
  },
);

defineSlots<{
  default?: (props: { message: string }) => unknown;
}>();

const container = ref<HTMLElement | null>(null);

const focus = async () => {
  await nextTick();
  container.value?.focus();
};

watch(
  () => props.message,
  (value, previous) => {
    if (value && !previous) void focus();
  },
);

onMounted(() => {
  if (props.message) void focus();
});
</script>

<template>
  <div :id="id" ref="container" data-slot="error" role="alert" tabindex="-1">
    <slot v-if="message" :message="message">
      <!-- The wrapper owns the live region; avoid a nested alert announcement. -->
      <Notice tone="error" role="status" aria-live="off">{{ message }}</Notice>
    </slot>
  </div>
</template>
