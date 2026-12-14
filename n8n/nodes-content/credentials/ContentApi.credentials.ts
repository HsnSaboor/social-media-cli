import type {
	IAuthenticateGeneric,
	ICredentialTestRequest,
	ICredentialType,
	INodeProperties,
} from 'n8n-workflow';

export class ContentApi implements ICredentialType {
	name = 'contentApi';
	displayName = 'Content API';
	documentationUrl = 'https://github.com/HsnSaboor/social-media-cli#readme';
	icon = { light: 'file:content.svg', dark: 'file:content.dark.svg' } as const;

	properties: INodeProperties[] = [
		{
			displayName: 'Base URL',
			name: 'baseUrl',
			type: 'string',
			default: 'https://api.content.mualim.app',
			required: true,
			description: 'Where smc-serve is reachable',
		},
		{
			displayName: 'Password',
			name: 'password',
			type: 'string',
			typeOptions: { password: true },
			default: '',
			required: true,
			description: 'The shared password smc-serve was started with',
		},
	];

	authenticate: IAuthenticateGeneric = {
		type: 'generic',
		properties: {
			headers: {
				Authorization: '=Bearer {{$credentials.password}}',
			},
		},
	};

	test: ICredentialTestRequest = {
		request: {
			baseURL: '={{$credentials.baseUrl}}',
			url: '/v1/auth/check',
			method: 'POST',
		},
	};
}
