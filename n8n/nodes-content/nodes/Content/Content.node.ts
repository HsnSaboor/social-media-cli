import {
	NodeOperationError,
	NodeConnectionTypes,
	type IExecuteFunctions,
	type INodeExecutionData,
	type INodeType,
	type INodeTypeDescription,
} from 'n8n-workflow';

import { draftDescription, runDraftOperation } from './actions/draft.operation';
import { postDescription, runPostOperation } from './actions/post.operation';
import { workspaceDescription, runWorkspaceOperation } from './actions/workspace.operation';
import { rethrow } from './transport/request';

export class Content implements INodeType {
	description: INodeTypeDescription = {
		displayName: 'Content',
		name: 'content',
		icon: { light: 'file:content.svg', dark: 'file:content.dark.svg' },
		group: ['input'],
		version: [1],
		subtitle: '={{$parameter["operation"] + ": " + $parameter["resource"]}}',
		description: 'Drafts, Zernio posts and workspace identity through the Content service',
		defaults: { name: 'Content' },
		usableAsTool: true,
		inputs: [NodeConnectionTypes.Main],
		outputs: [NodeConnectionTypes.Main],
		credentials: [{ name: 'contentApi', required: true }],
		properties: [
			{
				displayName: 'Resource',
				name: 'resource',
				type: 'options',
				noDataExpression: true,
				options: [
					{ name: 'Draft', value: 'draft' },
					{ name: 'Post', value: 'post' },
					{ name: 'Workspace', value: 'workspace' },
				],
				default: 'draft',
			},
			...draftDescription,
			...postDescription,
			...workspaceDescription,
		],
	};

	async execute(this: IExecuteFunctions): Promise<INodeExecutionData[][]> {
		const items = this.getInputData();
		const returnData: INodeExecutionData[] = [];

		for (let i = 0; i < items.length; i++) {
			const resource = this.getNodeParameter('resource', i) as string;
			const operation = this.getNodeParameter('operation', i) as string;
			try {
				let result: INodeExecutionData[];
				switch (resource) {
					case 'draft':
						result = await runDraftOperation.call(this, i, operation);
						break;
					case 'post':
						result = await runPostOperation.call(this, i, operation);
						break;
					case 'workspace':
						result = await runWorkspaceOperation.call(this, i, operation);
						break;
					default:
						throw new NodeOperationError(this.getNode(), `Unknown resource: ${resource}`, { itemIndex: i });
				}
				returnData.push(...result);
			} catch (error) {
				if (this.continueOnFail()) {
					returnData.push({ json: { error: (error as Error).message }, pairedItem: { item: i } });
					continue;
				}
				rethrow(error, this.getNode(), i);
			}
		}

		return [returnData];
	}
}
