<script lang="ts">
  import HouseIcon from '@lucide/svelte/icons/house'
  import PlusIcon from '@lucide/svelte/icons/plus'
  import ThemeToggle from '$lib/components/theme-toggle.svelte'
  import * as Sidebar from '$lib/components/ui/sidebar/index.js'
  import { Skeleton } from '$lib/components/ui/skeleton/index.js'
  import type { Project } from '$lib/api'
  import { router } from '$lib/router.svelte'
  import { openNewProject } from '$lib/ui-state.svelte'

  let { projects, loading }: { projects: Project[]; loading: boolean } = $props()

  const sidebar = Sidebar.useSidebar()
</script>

<Sidebar.Root>
  <Sidebar.Header>
    <a href="#/" class="flex items-center gap-2 px-2 py-1.5" onclick={() => sidebar.setOpenMobile(false)}>
      <img src="/favicon.svg" alt="" class="size-6" />
      <span class="font-semibold tracking-tight">Karya</span>
    </a>
  </Sidebar.Header>
  <Sidebar.Content>
    <Sidebar.Group>
      <Sidebar.GroupContent>
        <Sidebar.Menu>
          <Sidebar.MenuItem>
            <Sidebar.MenuButton isActive={router.route.project === null}>
              {#snippet child({ props })}
                <a href="#/" {...props} onclick={() => sidebar.setOpenMobile(false)}>
                  <HouseIcon />
                  <span>Home</span>
                </a>
              {/snippet}
            </Sidebar.MenuButton>
          </Sidebar.MenuItem>
        </Sidebar.Menu>
      </Sidebar.GroupContent>
    </Sidebar.Group>
    <Sidebar.Group>
      <Sidebar.GroupLabel>Projects</Sidebar.GroupLabel>
      <Sidebar.GroupAction
        class="max-md:top-1 max-md:right-1 max-md:w-10"
        aria-label="New project"
        title="New project"
        onclick={() => {
          sidebar.setOpenMobile(false)
          openNewProject()
        }}
      >
        <PlusIcon />
      </Sidebar.GroupAction>
      <Sidebar.GroupContent>
        <Sidebar.Menu>
          {#if loading}
            {#each { length: 5 } as _, i (i)}
              <Sidebar.MenuItem><Skeleton class="h-8 w-full" /></Sidebar.MenuItem>
            {/each}
          {:else}
            {#each projects as project (project.key)}
              <Sidebar.MenuItem>
                <Sidebar.MenuButton isActive={router.route.project === project.key}>
                  {#snippet child({ props })}
                    <a
                      href={router.href({ project: project.key, ticket: null, filters: { ...router.route.filters, area: '' } })}
                      {...props}
                      onclick={() => sidebar.setOpenMobile(false)}
                    >
                      <span class="truncate">{project.name}</span>
                      <span class="text-muted-foreground ml-auto font-mono text-[0.6875rem]">{project.key}</span>
                    </a>
                  {/snippet}
                </Sidebar.MenuButton>
              </Sidebar.MenuItem>
            {:else}
              <p class="text-muted-foreground px-2 text-sm">No projects yet.</p>
            {/each}
          {/if}
        </Sidebar.Menu>
      </Sidebar.GroupContent>
    </Sidebar.Group>
  </Sidebar.Content>
  <Sidebar.Footer>
    <p class="text-muted-foreground px-2 text-xs">Create and edit here. Deleting is done with the CLI.</p>
    <ThemeToggle />
  </Sidebar.Footer>
</Sidebar.Root>
