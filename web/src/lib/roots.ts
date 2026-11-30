// Roots, what a story is about (a task, or a Kelos Task no task started):
// comparing and naming them.

import type { KelosTaskKey, Root, TaskKey } from './model';

function sameTask(a: TaskKey, b: TaskKey): boolean {
	return a.instance === b.instance && a.id === b.id;
}

function sameKelosTask(a: KelosTaskKey, b: KelosTaskKey): boolean {
	return a.cluster === b.cluster && a.namespace === b.namespace && a.name === b.name;
}

/** Whether a and b are the same root. */
export function sameRoot(a: Root, b: Root): boolean {
	if (a.task) return b.task !== undefined && sameTask(a.task, b.task);
	return b.kelos !== undefined && sameKelosTask(a.kelos, b.kelos);
}

/**
 * What a reader calls root: "task 102 on vikunja.example.com", "Kelos Task
 * img-widgets-1 in cluster-a/agents".
 */
export function rootLabel(root: Root): string {
	if (root.task) return `task ${root.task.id} on ${root.task.instance}`;
	return `Kelos Task ${root.kelos.name} in ${root.kelos.cluster}/${root.kelos.namespace}`;
}

/** A root's short name, when its title is unknown: "task 201", "Kelos Task img-widgets-1". */
export function rootName(root: Root): string {
	if (root.task) return `task ${root.task.id}`;
	return `Kelos Task ${root.kelos.name}`;
}

/**
 * root's key as URL path segments, "/task/<instance>/<id>" or
 * "/kelos/<cluster>/<namespace>/<name>": the shape of both the API's story
 * paths and the frontend's story routes.
 */
export function rootSegments(root: Root): string {
	const enc = encodeURIComponent;
	if (root.task) return `/task/${enc(root.task.instance)}/${root.task.id}`;
	const { cluster, namespace, name } = root.kelos;
	return `/kelos/${enc(cluster)}/${enc(namespace)}/${enc(name)}`;
}
