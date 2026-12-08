<template>
  <div class="action-toolbar"><slot /></div>
</template>
<style scoped>
.action-toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--density-gap);
}
</style>
