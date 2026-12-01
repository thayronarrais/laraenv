import { OpenProjectFolder, OpenProjectInEditor, OpenProjectTerminal, OpenURL } from "../../wailsjs/go/main/App";
import type { config } from "../../wailsjs/go/models";
import type { CommandContext, RuntimeCommand } from "./types";

export type CommandProject = { name: string; workspaceName?: string; url?: string };

export function applyProjectWorkspaces(projects: CommandProject[], snapshot: config.ProjectWorkspaces): CommandProject[] {
  const groupNames = new Map(snapshot.groups.map(group => [group.id, group.name]));
  let updated = projects;
  projects.forEach((project, index) => {
    const name = groupNames.get(snapshot.assignments[project.name]) ?? "";
    if ((project.workspaceName ?? "") === name) return;
    if (updated === projects) updated = projects.slice();
    updated[index] = { ...project, workspaceName: name };
  });
  return updated;
}

export function projectDisplayName(project: CommandProject): string {
  return project.workspaceName ? `${project.name} · ${project.workspaceName}` : project.name;
}

export function buildProjectCommands(projects: CommandProject[], ctx: Pick<CommandContext, "t" | "openTerminal">): RuntimeCommand[] {
  const cmds: RuntimeCommand[] = [];
  const { t } = ctx;
  const groupProjects = t("commandCenter.pages.projects");
  for (const project of projects) {
    const { name, url } = project;
    const labelVars = { name: projectDisplayName(project) };
    cmds.push({
      id: `proj:term:${name}`,
      label: t("commandCenter.builtins.openTerminal", labelVars),
      group: groupProjects,
      complete: `${name} `,
      intent: { action: "openTerminal", project: name },
      run: () => { void OpenProjectTerminal(name, ""); },
      altRun: () => ctx.openTerminal({ project: name }),
    }, {
      id: `proj:folder:${name}`,
      label: t("commandCenter.builtins.openFolder", labelVars),
      group: groupProjects,
      intent: { action: "openFolder", project: name },
      run: () => OpenProjectFolder(name),
    }, {
      id: `proj:editor:${name}`,
      label: t("commandCenter.builtins.openInEditor", labelVars),
      group: groupProjects,
      intent: { action: "openEditor", project: name },
      run: () => OpenProjectInEditor(name, ""),
    });
    if (url) {
      cmds.push({
        id: `proj:browser:${name}`,
        label: t("commandCenter.builtins.openInBrowser", labelVars),
        group: groupProjects,
        hint: url,
        intent: { action: "openBrowser", url },
        run: () => OpenURL(url),
      });
    }
  }
  return cmds;
}
