<script lang="ts">
  import { Info, X } from "@lucide/svelte";
  import { onMount } from "svelte";
  import { trayNotice } from "./bridge";

  // Notice on top of the content on a desktop without tray icons; it is
  // asked once at start and stays hidden after closing until the next start.
  let notice = $state("");

  onMount(async () => {
    try {
      notice = await trayNotice();
    } catch {
      notice = "";
    }
  });
</script>

{#if notice}
  <div class="notice" role="status">
    <Info size={16} aria-hidden="true" />
    <span class="text">{notice} Closing this window keeps HLab running; the menu entry HLab opens it again.</span>
    <button type="button" class="close" aria-label="Close notice" onclick={() => (notice = "")}>
      <X size={16} aria-hidden="true" />
    </button>
  </div>
{/if}

<style>
  .notice {
    display: flex;
    align-items: center;
    gap: var(--s2);
    padding: var(--s2) var(--s6);
    border-bottom: 1px solid var(--border);
    background: var(--surface);
    color: var(--text);
  }
  .text {
    flex: 1;
  }
  .close {
    display: inline-flex;
    padding: var(--s1);
    border: 0;
    background: none;
    color: inherit;
    cursor: pointer;
  }
</style>
