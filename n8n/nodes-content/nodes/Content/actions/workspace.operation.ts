import {
	NodeOperationError,
	type IDataObject,
	type IExecuteFunctions,
	type INodeExecutionData,
	type INodeProperties,
} from 'n8n-workflow';

import { asRecords, contentRequest } from '../transport/request';

export const workspaceDescription: INodeProperties[] = [
	{
		displayName: 'Operation',
		name: 'operation',
		type: 'options',
		noDataExpression: true,
		displayOptions: { show: { resource: ['workspace'] } },
		options: [{ name: 'Get Identity', value: 'getIdentity', action: 'Get the workspace identity' }],
		default: 'getIdentity',
	},
	{
		displayName: 'Profile',
		name: 'profile',
		type: 'string',
		default: '',
		description: 'Workspace profile name; empty uses the service default',
		displayOptions: { show: { resource: ['workspace'], operation: ['getIdentity'] } },
	},
];

export async function runWorkspaceOperation(
	this: IExecuteFunctions,
	itemIndex: number,
	operation: string,
): Promise<INodeExecutionData[]> {
	if (operation !== 'getIdentity') {
		throw new NodeOperationError(this.getNode(), `Unknown workspace operation: ${operation}`, { itemIndex });
	}
	const profile = this.getNodeParameter('profile', itemIndex, '') as string;
	const qs: IDataObject = {};
	if (profile) qs.profile = profile;
	const identity = await contentRequest.call(this, { method: 'GET', path: '/v1/workspaces', qs });
	return asRecords(identity).map((json) => ({ json, pairedItem: { item: itemIndex } }));
}
