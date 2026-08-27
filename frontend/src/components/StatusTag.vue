<template>
  <span class="status" :class="'s-' + color">{{ text }}</span>
</template>

<script setup lang="ts">
defineProps<{ text: string; color: 'blue' | 'green' | 'orange' | 'purple' | 'gray' | 'red' }>()
</script>

<style scoped>
.status {
  font-size: 12px;
}
.s-blue {
  color: var(--primary);
}
.s-green {
  color: var(--green);
}
.s-orange {
  color: var(--orange);
}
.s-purple {
  color: var(--purple);
}
.s-gray {
  color: var(--text-3);
}
.s-red {
  color: #ff3d3d;
}
</style>
