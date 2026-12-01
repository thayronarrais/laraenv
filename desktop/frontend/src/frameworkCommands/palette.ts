import { projectDisplayName, type CommandProject } from '../commandCenter/projectCommands';
import type { RuntimeCommand } from '../commandCenter/types';
import type { Catalog, FrameworkCommand } from './FrameworkCommands';

export function frameworkPaletteCommands(catalog: Catalog, projects: CommandProject[], run: (project: string, command: FrameworkCommand) => void): RuntimeCommand[] {
  const names = new Map(projects.map(project => [project.name, projectDisplayName(project)]));
  return Object.entries(catalog).flatMap(([project, commands]) => commands.map(command => ({
    id: `framework:${project}:${command.id}`,
    label: command.label,
    group: names.get(project) ?? project, hint: command.command,
    intent: { action: 'frameworkCommand' as const, project, commandId: command.id },
    run: () => run(project, command),
  })));
}
