<script lang="ts">
  import HouseIcon from '@lucide/svelte/icons/house'
  import PlusIcon from '@lucide/svelte/icons/plus'
  import ThemeToggle from '$lib/components/theme-toggle.svelte'
  import * as Sidebar from '$lib/components/ui/sidebar/index.js'
  import { Skeleton } from '$lib/components/ui/skeleton/index.js'
  import type { Epic, Project } from '$lib/api'
  import { progressOf, sortEpics } from '$lib/meta'
  import { router } from '$lib/router.svelte'
  import { openNewProject } from '$lib/ui-state.svelte'

  let { projects, loading, epics = [] }: { projects: Project[]; loading: boolean; epics?: Epic[] } = $props()

  // The current project's open epics, under it; the Epics view lists the rest.
  const SHOWN = 8
  const openEpics = $derived(sortEpics(epics.filter((e) => e.status === 'open')))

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
                      href={router.href({ project: project.key, ticket: null, epic: null, filters: { ...router.route.filters, epic: '' } })}
                      {...props}
                      onclick={() => sidebar.setOpenMobile(false)}
                    >
                      <span class="truncate">{project.name}</span>
                      <span class="text-muted-foreground ml-auto font-mono text-[0.6875rem]">{project.key}</span>
                    </a>
                  {/snippet}
                </Sidebar.MenuButton>
                {#if router.route.project === project.key && openEpics.length}
                  <Sidebar.MenuSub aria-label="Epics of {project.name}">
                    {#each openEpics.slice(0, SHOWN) as epic (epic.slug)}
                      {@const counts = progressOf(epic.progress)}
                      <Sidebar.MenuSubItem>
                        <Sidebar.MenuSubButton isActive={router.route.epic === epic.slug}>
                          {#snippet child({ props })}
                            <a
                              href={router.href(router.epicRoute(project.key, epic.slug))}
                              {...props}
                              data-sidebar-epic={epic.slug}
                              onclick={() => sidebar.setOpenMobile(false)}
                            >
                              <!-- The name gives way; the count never shrinks, so it is always readable. -->
                              <span class="min-w-0 flex-1 truncate" title={epic.name}>{epic.name}</span>
                              <span class="text-muted-foreground shrink-0 text-[0.6875rem] tabular-nums">{counts.done}/{counts.of}</span>
                            </a>
                          {/snippet}
                        </Sidebar.MenuSubButton>
                      </Sidebar.MenuSubItem>
                    {/each}
                    {#if openEpics.length > SHOWN}
                      <Sidebar.MenuSubItem>
                        <Sidebar.MenuSubButton>
                          {#snippet child({ props })}
                            <a href={router.href(router.epicRoute(project.key, null))} {...props} onclick={() => sidebar.setOpenMobile(false)}>
                              <span class="text-muted-foreground">All {openEpics.length} epics…</span>
                            </a>
                          {/snippet}
                        </Sidebar.MenuSubButton>
                      </Sidebar.MenuSubItem>
                    {/if}
                  </Sidebar.MenuSub>
                {/if}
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
