// Example usage of the API client in components
import { createApiClient } from '../services/apiClient';
import { useAuth } from '@repo/auth/client';

export function ExampleComponent() {
    const { getToken } = useAuth();

    const handleApiCall = async () => {
        try {
            const token = await getToken();
            if (!token) {
                throw new Error('No authentication token');
            }

            const apiClient = createApiClient(token);

            // Example API calls
            const userResponse = await apiClient.get('/users/me');
            // const updateResponse = await apiClient.put('/users/me', { firstName: 'John' });

            console.log('User data:', userResponse.data);
            // console.log('Update result:', updateResponse.data);

        } catch (error) {
            console.error('API call failed:', error);
        }
    };

    return (
        <button onClick={handleApiCall}>
            Make API Call
        </button>
    );
}
