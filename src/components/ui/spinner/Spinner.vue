<script setup lang="ts">
import { Loader2Icon } from "@lucide/vue";

import type { HTMLAttributes } from "vue";
import { cn } from "cn";

const props = defineProps<{
  class?: HTMLAttributes["class"];
}>();
</script>

<template>
  <Loader2Icon
    data-slot="spinner"
    role="status"
    aria-label="加载中"
    :class="cn('size-4 animate-spin', props.class)"
  />
</template>
